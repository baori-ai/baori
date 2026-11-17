package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/registration"
)

// webhookOptions is what `guard webhooks` was told: the compiled connections, the connection, the registration the
// build names, the package's recipe, and where a secret the vendor issues is kept, by its env key name.
type webhookOptions struct {
	connections string
	connection  string
	address     string
	events      string
	recipe      string
	envFile     string
	secretKey   string
}

// The verbs of `guard webhooks`.
const (
	verbRegister = "register"
	verbState    = "state"
)

// maxRegistrationAnswer caps what a vendor's webhook API may send back.
const maxRegistrationAnswer = 1 << 20

// errPersonRegistration refuses a registration for a connection that signs in as a person, which needs a person.
var errPersonRegistration = errors.New("guard webhooks: this connection signs in as a person, so the guard " +
	"cannot register its webhook on its own; paste the address and events with the vendor instead")

// runWebhooks registers a connection's webhook with its vendor, or reads its state, signed in with the connection's
// own credential and only over its fenced network, and prints one JSON line that never holds a secret. A secret the
// vendor issues is kept in the env file under the connection's signing secret key, the old one moved beside it.
func runWebhooks(ctx context.Context, args []string, out io.Writer, env func(string) string,
	fence connections.Fence,
) error {
	if len(args) == 0 || (args[0] != verbRegister && args[0] != verbState) {
		return errors.New("guard webhooks: name a verb, register or state")
	}
	options, err := parseWebhooks(args[1:])
	if err != nil {
		return err
	}
	client, err := registrationClient(options, env, fence)
	if err != nil {
		return err
	}
	want := registration.Want{Address: options.address, Events: eventsOf(options.events)}
	state := client.Check
	if args[0] == verbRegister {
		state = client.Register
	}
	data, _ := json.Marshal(keptIssued(state(ctx, want), options))
	_, err = fmt.Fprintln(out, string(data))
	return err
}

// keptIssued stores an issued secret; a secret that could not be kept reports the registration failed, so nothing is
// shown as registered that would refuse every delivery.
func keptIssued(state registration.State, options webhookOptions) registration.State {
	if state.Issued == "" {
		return state
	}
	if options.envFile == "" || options.secretKey == "" ||
		registration.Keep(options.envFile, options.secretKey, state.Issued) != nil {
		return registration.State{
			State: registration.StateFailed, Created: state.Created,
			Reason: "the vendor issued a signing secret that could not be kept in the env file",
		}
	}
	state.Stored = true
	return state
}

func parseWebhooks(args []string) (webhookOptions, error) {
	var options webhookOptions
	flags := flag.NewFlagSet("webhooks", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.connections, "connections", ".baori/connections.json", "the compiled connections")
	flags.StringVar(&options.connection, "connection", "", "the connection")
	flags.StringVar(&options.address, "address", "", "the guard's public address of the webhook route")
	flags.StringVar(&options.events, "events", "", "the events the build subscribes to, comma separated")
	flags.StringVar(&options.recipe, "recipe", "", "the package's webhook registration, as JSON")
	flags.StringVar(&options.envFile, "env-file", "", "the env file a secret the vendor issues is kept in")
	flags.StringVar(&options.secretKey, "secret-key", "", "the env key of the connection's signing secret")
	if err := flags.Parse(args); err != nil {
		return options, fmt.Errorf("guard webhooks: %w, it takes --connections, --connection, --address, --events, "+
			"--recipe, --env-file and --secret-key", err)
	}
	if options.connection == "" || options.address == "" {
		return options, errors.New("guard webhooks: name the --connection and the --address")
	}
	return options, nil
}

func eventsOf(text string) []string {
	events := []string{}
	for event := range strings.SplitSeq(text, ",") {
		if event = strings.TrimSpace(event); event != "" {
			events = append(events, event)
		}
	}
	return events
}

// registrationClient signs each call with the connection's existing credential and sends it over the connection's
// fenced network, so it reaches only the hosts the connection declares.
func registrationClient(options webhookOptions, env func(string) string,
	fence connections.Fence,
) (registration.Client, error) {
	recipe, err := registration.ParseRecipe([]byte(options.recipe))
	if err != nil {
		return registration.Client{}, fmt.Errorf("guard webhooks: %w", err)
	}
	table, err := connections.Load(options.connections)
	if err != nil {
		return registration.Client{}, fmt.Errorf("guard webhooks: %w", err)
	}
	connection, found := table.Connections[options.connection]
	if !found {
		return registration.Client{}, fmt.Errorf("guard webhooks: no connection %s; run baori build",
			options.connection)
	}
	if connection.SignIn != nil && connection.SignIn.Kind == connections.SignInPerson {
		return registration.Client{}, errPersonRegistration
	}
	connection.Env = slices.DeleteFunc(slices.Clone(connection.Env), func(read connections.EnvKey) bool {
		return read.Key == options.secretKey
	})
	table.Connections[options.connection] = connection
	doer := &http.Client{
		Transport:     table.Network(options.connection, fence, maxRegistrationAnswer),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	source := connector.Source{Table: table, Env: env, Fence: fence}
	signIn, err := connector.NewSignIn(source, options.connection, doer, nil)
	if err != nil {
		return registration.Client{}, fmt.Errorf("guard webhooks: %w", err)
	}
	return registration.Client{Recipe: recipe, Doer: doer, Sign: signIn.Sign}, nil
}
