package install

import (
	"errors"

	"github.com/charmbracelet/huh"
)

// prompts is how the installation asks: my terminal, or a test's answers.
type prompts interface {
	// line asks for one line, kept off the screen when secret. valid says why it cannot stand.
	line(ask line) (string, error)
	pick(title, help string, choices []choice) ([]string, error)
	choose(title, help string, choices []choice) (string, error)
	confirm(title, help string) (bool, error)
}

type line struct {
	title, help, placeholder, initial string
	secret                            bool
	valid                             func(string) error
}

type choice struct{ value, label string }

// errStopped is a Ctrl-C.
var errStopped = errors.New("stopped")

type terminal struct{}

func show(field huh.Field) error {
	err := huh.NewForm(huh.NewGroup(field)).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return errStopped
	}
	return err
}

func (terminal) line(ask line) (string, error) {
	value := ask.initial
	input := huh.NewInput().Title(ask.title).Description(ask.help).Placeholder(ask.placeholder).Value(&value)
	if ask.secret {
		input.EchoMode(huh.EchoModePassword)
	}
	if ask.valid != nil {
		input.Validate(ask.valid)
	}
	err := show(input)
	return value, err
}

func shown(choices []choice) []huh.Option[string] {
	options := make([]huh.Option[string], len(choices))
	for index, one := range choices {
		options[index] = huh.NewOption(one.label, one.value)
	}
	return options
}

func (terminal) pick(title, help string, choices []choice) ([]string, error) {
	var values []string
	err := show(huh.NewMultiSelect[string]().Title(title).Description(help).Options(shown(choices)...).Value(&values))
	return values, err
}

func (terminal) choose(title, help string, choices []choice) (string, error) {
	var value string
	err := show(huh.NewSelect[string]().Title(title).Description(help).Options(shown(choices)...).Value(&value))
	return value, err
}

func (terminal) confirm(title, help string) (bool, error) {
	value := true
	err := show(huh.NewConfirm().Title(title).Description(help).Value(&value))
	return value, err
}
