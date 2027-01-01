package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	pinCancelled      = 99
	pinFullyCancelled = 198
	pinTimedOut       = 62
)

// pinWindow asks the PIN in a window of the system's own pinentry. The PIN comes back over a pipe: it is never an
// argument, a variable, a file or a line of a log.
type pinWindow struct {
	program string
	env     func(name string) string
}

func displayVariables() []string {
	return []string{"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR"}
}

// ready refuses at once where no window can open.
func (window pinWindow) ready() error {
	if window.env("DISPLAY") == "" && window.env("WAYLAND_DISPLAY") == "" {
		return deviceFailed("The PIN is asked in a window, and there is no display here. " +
			"Run the command again in a terminal of your desktop session.")
	}
	return nil
}

func (window pinWindow) ask(ctx context.Context, reason string) (string, error) {
	//nolint:gosec // The program has a fixed path and gets no argument.
	child := exec.CommandContext(ctx, window.program)
	child.Env = []string{}
	for _, name := range displayVariables() {
		if value := window.env(name); value != "" {
			child.Env = append(child.Env, name+"="+value)
		}
	}
	child.WaitDelay = time.Second
	to, err := child.StdinPipe()
	if err != nil {
		return "", err
	}
	from, err := child.StdoutPipe()
	if err != nil {
		return "", err
	}
	if child.Start() != nil {
		return "", deviceFailed("The PIN could not be asked. Install pinentry with a window, then try again.")
	}
	pin, err := talk(from, to, commandsFor(ctx, reason))
	_ = to.Close()
	_ = child.Wait()
	if ctx.Err() != nil {
		return "", timedOut()
	}
	return pin, err
}

// commandsFor leaves the person a part of the time for the touch that follows the PIN.
func commandsFor(ctx context.Context, reason string) []string {
	commands := []string{
		"SETTITLE Baori",
		"SETDESC Give the PIN of your hardware key to " + reason + ".%0AThen touch the key when it blinks.",
		"SETPROMPT PIN:",
	}
	if until, ok := ctx.Deadline(); ok {
		commands = append(commands, fmt.Sprintf("SETTIMEOUT %d", int(time.Until(until).Seconds()*2/3)+1))
	}
	return append(commands, "GETPIN")
}

func talk(from io.Reader, to io.Writer, commands []string) (string, error) {
	lines := bufio.NewScanner(from)
	if _, err := replyOf(lines); err != nil {
		return "", err
	}
	pin := ""
	for _, command := range commands {
		if _, err := io.WriteString(to, command+"\n"); err != nil {
			return "", err
		}
		data, err := replyOf(lines)
		if err != nil {
			return "", err
		}
		pin = data
	}
	if pin == "" {
		return "", cancelled()
	}
	return pin, nil
}

// replyOf reads up to the OK or ERR that ends one answer, and gives the data that came before it.
func replyOf(lines *bufio.Scanner) (string, error) {
	data := ""
	for lines.Scan() {
		word, rest, _ := strings.Cut(lines.Text(), " ")
		switch word {
		case "OK":
			return data, nil
		case "D":
			part, err := url.PathUnescape(rest)
			if err != nil {
				return "", deviceFailed("The PIN window gave an answer that cannot be read. Try again.")
			}
			data += part
		case "ERR":
			return "", pinRefusal(rest)
		}
	}
	return "", deviceFailed("The PIN window closed before it answered. Try again.")
}

// pinRefusal reads the low 16 bits of an error number, which say what happened; the others say which program it was.
func pinRefusal(rest string) refusal {
	word, _, _ := strings.Cut(rest, " ")
	number, err := strconv.ParseUint(word, 10, 32)
	if err != nil {
		number = 0
	}
	switch number & 0xffff {
	case pinCancelled, pinFullyCancelled:
		return cancelled()
	case pinTimedOut:
		return timedOut()
	default:
		return deviceFailed("The PIN window could not open. Run the command again in a terminal of your desktop session.")
	}
}
