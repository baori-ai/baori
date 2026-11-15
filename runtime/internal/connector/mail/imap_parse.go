package mail

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// errProtocol marks an IMAP answer the client cannot read or that refused a command.
var errProtocol = errors.New("the IMAP server's answer is refused")

// longestLine is the longest response line the client reads before it refuses the answer.
const longestLine = 1 << 16

var literalAt = regexp.MustCompile(`~?\{(\d{1,19})\+?\}$`)

// wire is one IMAP connection: commands written with a fresh tag, responses read with every literal and the whole
// answer capped by the live policy's largest answer, so an oversized literal is refused before any of it is read.
type wire struct {
	conn   net.Conn
	reader *bufio.Reader
	limit  int64
	read   int64
	tag    int
}

// response is one IMAP response: its text with each literal marker kept, and the literals in order.
type response struct {
	text     string
	literals [][]byte
}

func newWire(conn net.Conn, limit int64) *wire {
	return &wire{conn: conn, reader: bufio.NewReaderSize(conn, longestLine), limit: limit}
}

func (w *wire) line() (string, error) {
	data, err := w.reader.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return "", fmt.Errorf("%w: a response line is longer than %d bytes", errProtocol, longestLine)
	}
	if err != nil {
		return "", fmt.Errorf("%w: the answer broke off: %w", errProtocol, err)
	}
	w.read += int64(len(data))
	return strings.TrimRight(string(data), "\r\n"), nil
}

func (w *wire) literal(size int64) ([]byte, error) {
	if size > w.limit || w.read+size > w.limit {
		return nil, fmt.Errorf("%w: a literal of %d bytes is larger than the connection's largest answer of %d "+
			"bytes", connections.ErrTooLarge, size, w.limit)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(w.reader, data); err != nil {
		return nil, fmt.Errorf("%w: a literal broke off: %w", errProtocol, err)
	}
	w.read += size
	return data, nil
}

func (w *wire) response() (response, error) {
	var out response
	var text strings.Builder
	for {
		line, err := w.line()
		if err != nil {
			return out, err
		}
		text.WriteString(line)
		found := literalAt.FindStringSubmatch(line)
		if found == nil {
			out.text = text.String()
			return out, nil
		}
		size, err := strconv.ParseInt(found[1], 10, 64)
		if err != nil {
			return out, fmt.Errorf("%w: a literal size cannot be read", errProtocol)
		}
		data, err := w.literal(size)
		if err != nil {
			return out, err
		}
		out.literals = append(out.literals, data)
	}
}

// command sends one tagged command and reads its untagged responses until its tagged answer, which must be OK.
func (w *wire) command(text string) ([]response, error) {
	w.tag++
	tag := "b" + strconv.Itoa(w.tag)
	if _, err := io.WriteString(w.conn, tag+" "+text+"\r\n"); err != nil {
		return nil, fmt.Errorf("%w: the command could not be sent: %w", errProtocol, err)
	}
	var untagged []response
	for {
		got, err := w.response()
		if err != nil {
			return nil, err
		}
		if status, found := strings.CutPrefix(got.text, tag+" "); found {
			if !strings.HasPrefix(status, "OK") {
				return nil, fmt.Errorf("%w: %s answered %s", errProtocol, firstWord(text), status)
			}
			return untagged, nil
		}
		untagged = append(untagged, got)
	}
}

func firstWord(text string) string {
	word, _, _ := strings.Cut(text, " ")
	return word
}

// greeting reads the server's first line, which must be OK.
func (w *wire) greeting() error {
	got, err := w.response()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(got.text, "* OK") {
		return fmt.Errorf("%w: the server did not greet with OK", errProtocol)
	}
	return nil
}

// quoted writes a value as an IMAP quoted string. A value with a line break, a NUL or a character outside ASCII is
// refused, so no value can end a command early.
func quoted(value string) (string, error) {
	for _, r := range value {
		if r == '\r' || r == '\n' || r == 0 || r > 126 {
			return "", fmt.Errorf("%w: a value holds a line break or a character outside ASCII", errProtocol)
		}
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`, nil
}

// capabilities lists the words of every CAPABILITY response, upper-cased.
func capabilities(responses []response) []string {
	words := []string{}
	for _, got := range responses {
		if rest, found := strings.CutPrefix(got.text, "* CAPABILITY "); found {
			words = append(words, strings.Fields(strings.ToUpper(rest))...)
		}
	}
	return words
}
