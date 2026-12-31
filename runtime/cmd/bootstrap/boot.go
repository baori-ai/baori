package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

const (
	loopbackGuard, serverGuard = "127.0.0.1:4317", "0.0.0.0:4317"
	keyPort, keyRuntimeAPI     = "PORT", lambdart.Key
	keyConsole                 = "BAORI_GUARD_CONSOLE"
	keyWorkerPort              = "BAORI_WORKER_PORT"
	keyPortFile                = "BAORI_WORKER_PORT_FILE"
	defaultPortFile            = "/tmp/baori-worker.port"
)

// image names the files the runtime image holds and how long the bootstrap waits for the guard and the worker.
type image struct {
	guard, node, worker, plans, entries, workerBase string
	// storeConfig and connections are the compiled store choice and connections; data is the writable folder.
	storeConfig, connections, data string
	// slicePolicy is the pace of long loops on this host, covered by the image signature.
	slicePolicy string
	// extra are the further flags a job gave guard serve after the serve argument.
	extra []string
	tries int
	pause time.Duration
	// started is told of each process the bootstrap starts and leaves running. The image itself needs none, as its
	// container ends them; a test ends them with it.
	started func(*exec.Cmd)
}

// imageFiles are the fixed paths baked into the runtime image.
func imageFiles() image {
	return image{
		guard: "/var/task/guard", node: "/var/task/node", worker: "/var/task/worker.mjs",
		plans: "/var/task/plans", entries: "/var/task/entries.json", workerBase: "http://127.0.0.1:4318",
		storeConfig: "/var/task/store.json", connections: "/var/task/connections.json", data: "/tmp/baori",
		slicePolicy: "/var/task/slice-policy.json",
		tries:       200, pause: 100 * time.Millisecond,
	}
}

// run starts the guard and the worker, says whether both came up, then serves: the Runtime API loop under Lambda, or
// the guard as a long-running server. It gives the process's exit code.
func run(ctx context.Context, getenv func(string) string, img image, log io.Writer) int {
	api, under := lambdart.Under(getenv)
	addr := guardAddr(getenv, under)
	warnNoStore(log, img, under)
	img, err := bringUpWorker(ctx, getenv, img, log)
	if err != nil {
		_, _ = fmt.Fprintln(log, err)
		return exitRefused
	}
	guard := img.start(log, img.guard, guardArgs(getenv, img, addr)...)
	guardUp := img.waitTCP(ctx, probeAddr(addr))
	version, workerUp := img.waitWorker(ctx)
	_, _ = fmt.Fprintf(log, "bootstrap: mode=%s guard up=%v, worker up=%v (node %s)\n",
		modeWord(under), guardUp, workerUp, version)
	if !under {
		return serve(guard, log)
	}
	ended := ending(guard)
	err = lambdart.Loop{
		API: api, Guard: "http://" + probeAddr(addr), Fallback: answer(true, workerUp, version),
		Ready: img.ready("http://"+probeAddr(addr), ended), Ended: ended,
		Wake:    waker(log, img.guard, guardArgs(getenv, img, addr)),
		Control: controller(log, img.guard, guardArgs(getenv, img, addr)),
	}.Run(ctx)
	_, _ = fmt.Fprintf(log, "bootstrap: the Runtime API loop ended: %v\n", err)
	return 1
}

// guardArgs runs the guard serving on the chosen address, on the image's declared store (storeArgs), in the mode
// BAORI_GUARD_MODE names, fakes when unset. A non-loopback address, how the server mode publishes a port, needs the
// guard's explicit --allow-remote, which the container boundary and the customer's front door gate; the Lambda
// loopback never carries it. BAORI_GUARD_CONSOLE, checked by bringUpWorker, goes on as --console.
func guardArgs(getenv func(string) string, img image, addr string) []string {
	return withPace(append(imageArgs(getenv, img, addr), img.extra...), img)
}

// imageArgs are the flags of guard serve this image and its settings name.
func imageArgs(getenv func(string) string, img image, addr string) []string {
	args := append([]string{"serve"}, storeArgs(getenv, img)...)
	args = append(args, "--addr", addr, "--worker", img.workerBase, "--plans", img.plans, "--entries", img.entries)
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "127.0.0.1" {
		args = append(args, "--allow-remote")
	}
	if mode := getenv("BAORI_GUARD_MODE"); mode != "" {
		args = append(args, "--mode", mode)
	}
	if console := getenv(keyConsole); console != "" {
		args = append(args, "--console", console)
	}
	return args
}

// withPace gives the guard the image's slice policy file as its last flag, so no flag a job passes on names another.
func withPace(args []string, img image) []string {
	return append(args, "--slice-policy", img.slicePolicy)
}

// checkConsole refuses a BAORI_GUARD_CONSOLE that is not an http or https address; unset is fine.
func checkConsole(getenv func(string) string) error {
	u, err := url.Parse(getenv(keyConsole))
	if getenv(keyConsole) != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
		return fmt.Errorf("bootstrap: %s must be an http or https address such as https://console.example.com", keyConsole)
	}
	return nil
}

// workerPort reads BAORI_WORKER_PORT, 4318 when unset; a value that is not a whole number from 0 to 65535 is refused.
func workerPort(getenv func(string) string) (int, error) {
	port, err := strconv.Atoi(cmp.Or(getenv(keyWorkerPort), "4318"))
	if err != nil || port < 0 || port > 65535 {
		return 0, fmt.Errorf("bootstrap: %s must be a whole number from 0 to 65535, 0 for any free port", keyWorkerPort)
	}
	return port, nil
}

// bringUpWorker checks the settings, removes any stale port file, starts the worker and gives the image with workerBase
// following BAORI_WORKER_PORT (unset leaves the image's own). With port 0 it waits for the worker's port file.
func bringUpWorker(ctx context.Context, getenv func(string) string, img image, log io.Writer) (image, error) {
	port, err := workerPort(getenv)
	if err != nil {
		return img, err
	}
	if err = checkConsole(getenv); err != nil {
		return img, err
	}
	file := cmp.Or(getenv(keyPortFile), defaultPortFile)
	if err := os.Remove(file); port == 0 && err != nil && !os.IsNotExist(err) {
		return img, fmt.Errorf("bootstrap: removing the stale worker port file %s (%s): %w", file, keyPortFile, err)
	}
	img.start(log, img.node, img.worker)
	if getenv(keyWorkerPort) != "" {
		if port == 0 {
			port, err = img.waitPortFile(ctx, file)
		}
		img.workerBase = "http://127.0.0.1:" + strconv.Itoa(port)
	}
	return img, err
}

// waitPortFile waits the image's tries for the worker's port file, and takes it only as a whole number 1 to 65535.
func (img image) waitPortFile(ctx context.Context, file string) (int, error) {
	for range img.tries {
		if raw, err := os.ReadFile(file); err == nil { //nolint:gosec // the port file the image's own setting names
			port, err := strconv.Atoi(strings.TrimSpace(string(raw)))
			if err != nil || port < 1 || port > 65535 {
				return 0, fmt.Errorf("bootstrap: the worker port file %s holds %q, not a port from 1 to 65535", file, raw)
			}
			return port, nil
		}
		img.rest(ctx)
	}
	return 0, fmt.Errorf("bootstrap: the worker wrote no port to %s (%s) in time", file, keyPortFile)
}

// wakeArgs is the guard's wake command for one scheduler wake: the same mode, plans, entries, worker and store flags
// as serve, less the listening address serve alone takes, then the payload as --wake and the invocation's time left.
func wakeArgs(serve []string, payload []byte, timeLeft time.Duration) []string {
	args := append(wakeFlags(serve), "--wake", string(payload))
	if timeLeft > 0 {
		args = append(args, "--time-left", timeLeft.String())
	}
	return args
}

// wakeFlags is guard wake with serve's flags, less the listening address serve alone takes.
func wakeFlags(serve []string) []string {
	args := []string{passWake}
	for i := 1; i < len(serve); i++ {
		switch serve[i] {
		case "--addr":
			i++
		case "--allow-remote":
		default:
			args = append(args, serve[i])
		}
	}
	return args
}

// waker runs the guard's own wake command for each scheduler wake, its output to the log; a wake the command does
// not handle is an error, which the Runtime API loop reports so the scheduler retries.
func waker(log io.Writer, guard string, serve []string) lambdart.WakeFunc {
	return func(ctx context.Context, payload []byte, timeLeft time.Duration) error {
		cmd := exec.CommandContext(ctx, guard, wakeArgs(serve, payload, timeLeft)...) //nolint:gosec // fixed image path
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("bootstrap: guard wake: %w", err)
		}
		return nil
	}
}

// guardAddr serves on the loopback under Lambda, and on every interface as a server so the published port reaches it:
// the port the cloud names in PORT, as Container Apps, Cloud Run and App Platform do, else 4317.
func guardAddr(getenv func(string) string, under bool) string {
	if override := getenv("BAORI_GUARD_ADDR"); override != "" {
		return override
	}
	if under {
		return loopbackGuard
	}
	if port := getenv(keyPort); port != "" {
		return net.JoinHostPort("0.0.0.0", port)
	}
	return serverGuard
}

// probeAddr dials the loopback even when the guard listens on every interface.
func probeAddr(addr string) string {
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "0.0.0.0" || host == "") {
		return net.JoinHostPort("127.0.0.1", port)
	}
	return addr
}

func modeWord(under bool) string {
	if under {
		return "lambda"
	}
	return "server"
}

// start runs a fixed file of the image beside the bootstrap, writing its output to the log; it gives nil when the
// file could not be started.
func (img image) start(log io.Writer, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...) //nolint:gosec,noctx // fixed paths baked into the image, alive with the process
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(log, "bootstrap: starting %s: %v\n", name, err)
		return nil
	}
	if img.started != nil {
		img.started(cmd)
	}
	return cmd
}

// waitTCP says whether the address takes a connection within the image's tries.
func (img image) waitTCP(ctx context.Context, address string) bool {
	dialer := net.Dialer{Timeout: 200 * time.Millisecond}
	for range img.tries {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			_ = conn.Close()
			return true
		}
		img.rest(ctx)
	}
	return false
}

// rest waits the image's pause between tries, or until the context ends.
func (img image) rest(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(img.pause):
	}
}

// waitWorker gives the worker's Node version once it answers within the image's tries.
func (img image) waitWorker(ctx context.Context) (string, bool) {
	for range img.tries {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, img.workerBase+"/version", nil)
		if err != nil {
			return "", false
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			return strings.TrimSpace(string(body)), true
		}
		img.rest(ctx)
	}
	return "", false
}

// serve keeps the image up as a long-running server: it blocks on the guard so the container lives as long as the guard
// does, with the worker running beside it.
func serve(guard *exec.Cmd, log io.Writer) int {
	if guard == nil {
		_, _ = fmt.Fprintln(log, "bootstrap: the guard did not start")
		return 1
	}
	if err := guard.Wait(); err != nil {
		_, _ = fmt.Fprintf(log, "bootstrap: the guard exited: %v\n", err)
		return 1
	}
	return 0
}

// answer is the fixed answer the driver's warm-up ping gets once the guard serves: whether the guard and the worker
// started, and the worker's Node version.
func answer(guardUp, workerUp bool, version string) []byte {
	return fmt.Appendf(nil, `{"guard":%q,"worker":%q,"node":%q,"answered":true}`,
		upWord(guardUp), upWord(workerUp), version)
}

func upWord(up bool) string {
	if up {
		return "started"
	}
	return "down"
}
