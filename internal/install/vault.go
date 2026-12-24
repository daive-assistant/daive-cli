package install

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// fillVault makes the project's vault, with the bridges and the secrets I give it now.
func fillVault(folder, command string, secrets []secret, ask prompts, out io.Writer) error {
	kept, err := openVault(command, folder)
	if err != nil {
		return fmt.Errorf("the vault could not be made: %w", err)
	}
	defer kept.close()
	if len(secrets) == 0 && len(kept.bridges) == 0 {
		return nil
	}
	now, err := ask.confirm("Make the vault now?", vaultHelp(secrets, kept.bridges))
	if err != nil || !now {
		return err
	}
	if err := choosePhrase(kept, ask, out); err != nil {
		return err
	}
	opened, err := addBridges(kept, ask, out)
	if err != nil {
		return err
	}
	for _, one := range secrets {
		if err := keepSecret(kept, one, opened, ask, out); err != nil {
			return err
		}
	}
	return nil
}

func vaultHelp(secrets []secret, bridges []bridgeType) string {
	var held []string
	for _, bridge := range bridges {
		held = append(held, "a bridge to "+bridge.Label)
	}
	for _, one := range secrets {
		held = append(held, one.plugin.Name+" ("+one.Label+")")
	}
	return "It holds your secrets, encrypted on this machine: neither Claude nor a plugin reads them.\nYou can put in it now: " + strings.Join(held, ", ") + "."
}

// again tells why the vault refused, and lets the question be asked again; any other failure ends.
func again(err error, out io.Writer) error {
	var why refused
	if errors.As(err, &why) {
		fmt.Fprintln(out, why)
		return nil
	}
	return err
}

func choosePhrase(kept *vault, ask prompts, out io.Writer) error {
	for {
		phrase, err := ask.line(line{
			title:  "Choose the vault's passphrase",
			help:   "It is asked once each time Daive starts. Nobody can give it back to you.",
			secret: true,
		})
		if err != nil {
			return err
		}
		repeated, err := ask.line(line{title: "The same again", secret: true})
		if err != nil {
			return err
		}
		if phrase != repeated {
			fmt.Fprintln(out, "You typed two different passphrases.")
			continue
		}
		err = kept.create(phrase)
		if err == nil {
			return nil
		}
		if err := again(err, out); err != nil {
			return err
		}
	}
}

// bridge is one I added: what I call it, and how a secret is named in it.
type bridge struct {
	id, label string
	kind      bridgeType
}

func addBridges(kept *vault, ask prompts, out io.Writer) ([]bridge, error) {
	var added []bridge
	for _, kind := range kept.bridges {
		for {
			yes, err := ask.confirm("Add a bridge to "+kind.Label+"?", "Your secrets are then read there, and never written on this machine.")
			if err != nil {
				return nil, err
			}
			if !yes {
				break
			}
			one, err := addBridge(kept, kind, ask)
			if err == nil {
				fmt.Fprintf(out, "%s answers.\n", one.label)
				added = append(added, one)
				break
			}
			if err := again(err, out); err != nil {
				return nil, err
			}
		}
	}
	return added, nil
}

func addBridge(kept *vault, kind bridgeType, ask prompts) (bridge, error) {
	label, err := ask.line(line{title: "What do you call this bridge?", initial: kind.Label})
	if err != nil {
		return bridge{}, err
	}
	if label = strings.TrimSpace(label); label == "" {
		label = kind.Label
	}
	fields := map[string]string{}
	for _, field := range kind.Fields {
		answer, err := ask.line(line{
			title: label + ": " + field.Label, help: field.Help, initial: field.Default, secret: field.Secret,
		})
		if err != nil {
			return bridge{}, err
		}
		fields[field.Name] = answer
	}
	id, err := kept.addBridge(kind.Type, label, fields)
	return bridge{id, label, kind}, err
}

func keepSecret(kept *vault, one secret, bridges []bridge, ask prompts, out io.Writer) error {
	title := one.plugin.Name + ": " + one.Label
	help := strings.TrimSpace(one.Help + "\nIt is sent to " + originOf(one.to) + " alone.")
	choices := []choice{{typed, "Type it here"}}
	for _, bridge := range bridges {
		choices = append(choices, choice{bridge.id, "Read it from " + bridge.label})
	}
	choices = append(choices, choice{later, "Later, on the vault's page"})
	for {
		where, err := ask.choose(title, help, choices)
		if err != nil || where == later {
			return err
		}
		from := source{bridge: where}
		if where == typed {
			from = source{}
			from.value, err = ask.line(line{title: title, help: help, secret: true})
		} else {
			reference := bridgeOf(bridges, where).kind.Reference
			from.reference, err = ask.line(line{title: title + ". " + reference.Label, help: reference.Help})
		}
		if err != nil {
			return err
		}
		err = kept.keep(one.plugin.Plugin, one.Name, one.to, from)
		if err == nil {
			fmt.Fprintf(out, "%s is in the vault.\n", title)
			return nil
		}
		if err := again(err, out); err != nil {
			return err
		}
	}
}

func bridgeOf(bridges []bridge, id string) bridge {
	for _, one := range bridges {
		if one.id == id {
			return one
		}
	}
	return bridge{}
}

func originOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	return parsed.Scheme + "://" + parsed.Host
}
