package builder

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// maxOutput bounds what a build's output and an image's /var/task may hold.
const maxOutput = 64 << 20

// Dockerfile is the B26 agent image layout, line for line what packages/baori's agentDockerfile writes and what
// packages/contract/conformance/image-layout/Dockerfile pins.
func Dockerfile(cfg Config) string {
	return strings.Join([]string{
		"FROM " + cfg.RuntimeImage,
		"COPY .baori/plans /var/task/plans",
		"COPY .baori/entries.json /var/task/entries.json",
		"COPY .baori/tools.json /var/task/tools.json",
		"USER 2000:2000",
		"EXPOSE " + strconv.Itoa(cfg.Port),
		`CMD [ "bootstrap" ]`,
	}, "\n") + "\n"
}

// imageContext is the tar context of the agent image: the B26 Dockerfile and the build's output, nothing else.
func imageContext(cfg Config, files map[string][]byte) io.Reader {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	names := []string{"Dockerfile"}
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names[1:])
	all := map[string][]byte{"Dockerfile": []byte(Dockerfile(cfg))}
	for name, body := range files {
		all[name] = body
	}
	for _, name := range names {
		body := all[name]
		header := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), ModTime: time.Unix(0, 0)}
		_ = tw.WriteHeader(header)
		_, _ = tw.Write(body)
	}
	_ = tw.Close()
	return &out
}

// output reads the build's .baori folder and keeps the B26 parts alone: plans, entries.json and tools.json. A link
// among them, a missing entries.json or tools.json, or output holding a canary fails the build.
func (b *Builder) output(ctx context.Context, run *sandboxRun) (map[string][]byte, error) {
	stream, err := b.docker.Archive(ctx, run.builder, outputPath)
	if err != nil {
		return nil, failed(CodeFailed)
	}
	defer func() { _ = stream.Close() }()
	files, err := readTree(stream, ".baori/", wanted)
	if err != nil {
		return nil, failed(CodeFailed)
	}
	for _, body := range files {
		if code, ok := run.marks.caught(body); ok {
			return nil, failed(code)
		}
	}
	if files[".baori/entries.json"] == nil || files[".baori/tools.json"] == nil {
		return nil, failed(CodeFailed)
	}
	return files, nil
}

// wanted keeps the B26 parts of a build's .baori folder.
func wanted(name string) bool {
	return name == ".baori/entries.json" || name == ".baori/tools.json" || strings.HasPrefix(name, ".baori/plans/")
}

// errUnsafeEntry is a tar entry the builder will not take: a link, a device, or a path that climbs out.
var errUnsafeEntry = errors.New("builder: the output holds a link or a path outside its folder")

// readTree reads the regular files of a tar stream under root that keep says to keep, by their name in the stream.
func readTree(stream io.Reader, root string, keep func(string) bool) (map[string][]byte, error) {
	tr := tar.NewReader(stream)
	files := map[string][]byte{}
	total := int64(0)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		name := path.Clean(header.Name)
		take, err := taken(header, root, keep)
		if err != nil {
			return nil, err
		}
		if !take {
			continue
		}
		total += header.Size
		if total > maxOutput {
			return nil, errUnsafeEntry
		}
		body, err := io.ReadAll(io.LimitReader(tr, header.Size))
		if err != nil {
			return nil, err
		}
		files[name] = body
	}
}

// taken says whether a tar entry is a file to keep, and refuses a link, a device or a climbing path among them.
func taken(header *tar.Header, root string, keep func(string) bool) (bool, error) {
	name := path.Clean(header.Name)
	if !strings.HasPrefix(name+"/", root) || !keep(name) || header.Typeflag == tar.TypeDir {
		return false, nil
	}
	if header.Typeflag != tar.TypeReg || strings.Contains(header.Name, "..") {
		return false, errUnsafeEntry
	}
	return true, nil
}

// Layouts reads /var/task of a built or pulled image: it creates a container from the image that never starts,
// reads the folder and removes the container.
type Layouts struct {
	Docker *engine.Client
}

// Read gives the B26 files under /var/task (plans, entries.json and tools.json) by their path relative to it.
func (l Layouts) Read(ctx context.Context, image string) (chain.Layout, error) {
	name := "baori-layout-" + strings.NewReplacer(":", "-", "/", "-", "@", "-").Replace(image)
	id, err := l.Docker.Create(ctx, engine.Sandbox{Name: name, Image: image, Network: "none", User: builderUser})
	if err != nil {
		return chain.Layout{}, err
	}
	defer func() { _ = l.Docker.Remove(context.WithoutCancel(ctx), id) }()
	stream, err := l.Docker.Archive(ctx, id, "/var/task")
	if err != nil {
		return chain.Layout{}, err
	}
	defer func() { _ = stream.Close() }()
	files, err := readTree(stream, "task/", func(name string) bool {
		return wanted(".baori/" + strings.TrimPrefix(name, "task/"))
	})
	if err != nil {
		return chain.Layout{}, err
	}
	layout := chain.Layout{Files: map[string][]byte{}}
	for name, body := range files {
		layout.Files[strings.TrimPrefix(name, "task/")] = body
	}
	return layout, nil
}
