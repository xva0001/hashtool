package cli

import (
	"fmt"
	"regexp"
	"strings"
)

type options struct {
	hashArgs  []string
	output    bool
	recursive bool
	regex     *regexp.Regexp
	regexSet  bool
	target    string
	targetSet bool
	strings   []string
	help      bool
	version   bool
	paths     []string
}

type usageError struct {
	msg string
}

func (e *usageError) Error() string { return e.msg }

func usageErrorf(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

func parseOptions(args []string) (*options, error) {
	o := &options{}
	endOptions := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if endOptions {
			o.paths = append(o.paths, arg)
			continue
		}
		if arg == "--" {
			endOptions = true
			continue
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			o.paths = append(o.paths, arg)
			continue
		}

		name, inline, hasInline := splitFlag(arg)
		switch name {
		case "-h", "--hash":
			value, err := flagValue(args, &i, inline, hasInline, name)
			if err != nil {
				return nil, err
			}
			o.hashArgs = append(o.hashArgs, splitHashList(value)...)

		case "-o", "--output":
			if hasInline {
				return nil, usageErrorf("flag %s does not take a value", name)
			}
			o.output = true

		case "-r", "--recursive":
			if hasInline {
				return nil, usageErrorf("flag %s does not take a value", name)
			}
			o.recursive = true

		case "-regx", "--regx", "-regex", "--regex":
			if o.regexSet {
				return nil, usageErrorf("only one regex pattern may be specified")
			}
			value, err := flagValue(args, &i, inline, hasInline, name)
			if err != nil {
				return nil, err
			}
			re, err := regexp.Compile(value)
			if err != nil {
				return nil, usageErrorf("invalid regular expression: %v", err)
			}
			o.regex = re
			o.regexSet = true

		case "-t", "--target":
			if o.targetSet {
				return nil, usageErrorf("only one -t target file may be specified")
			}
			value, err := flagValue(args, &i, inline, hasInline, name)
			if err != nil {
				return nil, err
			}
			o.target = value
			o.targetSet = true

		case "-s", "--string":
			value, err := flagValue(args, &i, inline, hasInline, name)
			if err != nil {
				return nil, err
			}
			o.strings = append(o.strings, value)

		case "--help", "-help":
			if hasInline {
				return nil, usageErrorf("flag %s does not take a value", name)
			}
			o.help = true

		case "--version":
			if hasInline {
				return nil, usageErrorf("flag %s does not take a value", name)
			}
			o.version = true

		default:
			return nil, usageErrorf("unknown option %s", name)
		}
	}

	return o, nil
}

func splitFlag(arg string) (name, value string, hasValue bool) {
	if idx := strings.IndexByte(arg, '='); idx >= 0 {
		return arg[:idx], arg[idx+1:], true
	}
	return arg, "", false
}

func flagValue(args []string, i *int, inline string, hasInline bool, name string) (string, error) {
	if hasInline {
		return inline, nil
	}
	if *i+1 >= len(args) {
		return "", usageErrorf("flag %s requires a value", name)
	}
	*i++
	return args[*i], nil
}

func splitHashList(value string) []string {
	parts := strings.Split(value, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func validateOptions(o *options) error {
	if o.targetSet {
		if o.regexSet {
			return usageErrorf("-t cannot be combined with -regx")
		}
		if o.recursive {
			return usageErrorf("-t cannot be combined with -r")
		}
		if len(o.strings) > 0 {
			return usageErrorf("-t cannot be combined with -s")
		}
		if len(o.paths) > 0 {
			return usageErrorf("-t cannot be combined with positional paths")
		}
		return nil
	}

	if len(o.strings) > 0 {
		if o.regexSet {
			return usageErrorf("-s cannot be combined with -regx")
		}
		if o.recursive {
			return usageErrorf("-s cannot be combined with -r")
		}
		if len(o.paths) > 0 {
			return usageErrorf("-s cannot be combined with positional paths")
		}
		if o.output {
			return usageErrorf("-s cannot be combined with -o")
		}
		return nil
	}

	if len(o.paths) == 0 && !o.regexSet {
		return usageErrorf("no input files; use -t, -regx, -s, or a path")
	}
	return nil
}
