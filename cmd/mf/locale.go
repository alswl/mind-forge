package main

import (
	"context"
	"slices"
	"strings"

	"github.com/alswl/mind-forge/internal/i18n"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const localeFlag = "lang"

type localeContextKey struct{}

func commandPrinter(c *cobra.Command) *i18n.Printer {
	if ctx := c.Context(); ctx != nil {
		printer, _ := ctx.Value(localeContextKey{}).(*i18n.Printer)
		return printer
	}
	return nil
}

// invocationLanguage reads the same flag shapes Cobra will use. It leaves
// argv and flag values alone so the real parse still reports the first error.
func invocationLanguage(root *cobra.Command, args []string, env string) (string, []string) {
	locale := "en"
	if env == "zh-CN" {
		locale = env
	}
	if !slices.ContainsFunc(args, func(arg string) bool {
		return arg == "--"+localeFlag || strings.HasPrefix(arg, "--"+localeFlag+"=")
	}) {
		return locale, args
	}
	selected, _, _ := root.Find(args)
	flags := selected.Flags()
	inherited := selected.InheritedFlags()
	var ordinary []string
	var explicit string
	count := 0
	for i := 0; i < len(args); {
		arg := args[i]
		if arg == "--" {
			ordinary = append(ordinary, args[i:]...)
			break
		}
		var flag *pflag.Flag
		var attached bool
		value := ""
		switch {
		case strings.HasPrefix(arg, "--"):
			var name string
			name, value, attached = strings.Cut(arg[2:], "=")
			flag = flags.Lookup(name)
			if flag == nil {
				flag = inherited.Lookup(name)
			}
		case len(arg) > 1 && arg[0] == '-':
			flag = shortValueFlag(flags, inherited, arg[1:])
		}
		next := i + 1
		if flag != nil && flag.NoOptDefVal == "" && !attached && next < len(args) {
			value = args[next]
			next++
		}
		if flag != nil && flag.Name == localeFlag {
			count++
			explicit = value
		} else {
			ordinary = append(ordinary, args[i:next]...)
		}
		i = next
	}
	if count == 1 && (explicit == "en" || explicit == "zh-CN") {
		locale = explicit
	}
	if count == 0 {
		return locale, args
	}
	return locale, ordinary
}

// Only a final value-taking shorthand can consume the next argv entry.
func shortValueFlag(flags, inherited *pflag.FlagSet, cluster string) *pflag.Flag {
	for i := 0; i < len(cluster); i++ {
		name := cluster[i : i+1]
		flag := flags.ShorthandLookup(name)
		if flag == nil {
			flag = inherited.ShorthandLookup(name)
		}
		if flag == nil || i+1 < len(cluster) && cluster[i+1] == '=' {
			return nil
		}
		if flag.NoOptDefVal == "" {
			if i+1 == len(cluster) {
				return flag
			}
			return nil
		}
	}
	return nil
}

func withPrinter(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, localeContextKey{}, i18n.New(locale))
}
