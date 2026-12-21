package instances

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type options struct {
	name, all, command string
	count, timeout     int
	args               []string
}

func parse(argv []string) (*options, error) {
	o := &options{count: 1, timeout: 60, all: "false"}
	for len(argv) > 0 && strings.HasPrefix(argv[0], "--") && argv[0] != "--" {
		flag, value, joined := strings.Cut(argv[0], "=")
		argv = argv[1:]
		if !joined {
			if len(argv) == 0 {
				return nil, errors.New("argument " + flag + ": expected one argument")
			}
			value, argv = argv[0], argv[1:]
		}
		var err error
		switch flag {
		case "--name":
			o.name = value
		case "--all":
			o.all = value
			if value != "true" && value != "false" {
				err = fmt.Errorf("argument --all: invalid choice: '%s' (choose from 'true', 'false')", value)
			}
		case "--count", "--timeout":
			n, convErr := strconv.Atoi(value)
			if convErr != nil {
				return nil, fmt.Errorf("argument %s: invalid int value: '%s'", flag, value)
			}
			if flag == "--count" {
				o.count = n
			} else {
				o.timeout = n
			}
		default:
			err = errors.New("unrecognized arguments: " + flag)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(argv) == 0 || !slices.Contains([]string{"up", "ensure", "ssh", "exec", "inventory", "status", "down"}, argv[0]) {
		return nil, errors.New("usage: runraft [--name NAME] [--count N] [--timeout MIN] [--all true|false] {up,ensure,ssh,exec,inventory,status,down} [ARGS...]")
	}
	o.command, o.args = argv[0], argv[1:]
	return o, nil
}
