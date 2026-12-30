package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func DoCredentialWeights(args []string) int {
	// NOTE: Bound the expanded output, not just the length of each repeat count.
	const maxCredentials = 100_000
	multipliers := make([]string, len(args))
	counts := make([]int, len(args))
	total := 0
	for i, arg := range args {
		value, repeat, repeated := strings.Cut(arg, "*")
		count := 1
		if repeated {
			n, err := strconv.Atoi(repeat)
			if err != nil || n < 1 {
				_, _ = fmt.Fprintf(os.Stderr, "argument %d: expected MULTIPLIER*COUNT with a positive integer count\n", i+1)
				return 2
			}
			count = n
		}
		if count > maxCredentials-total {
			_, _ = fmt.Fprintf(os.Stderr, "at most %d credentials can be printed at once\n", maxCredentials)
			return 2
		}
		multipliers[i], counts[i] = value, count
		total += count
	}

	weights, err := coreauth.WeightsFromMultipliers(multipliers)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 2
	}
	output := make([]string, 0, total)
	for i, weight := range weights {
		text := strconv.FormatInt(weight, 10)
		for range counts[i] {
			output = append(output, text)
		}
	}
	if _, errWrite := fmt.Fprintln(os.Stdout, strings.Join(output, " ")); errWrite != nil {
		_, _ = fmt.Fprintln(os.Stderr, errWrite)
		return 1
	}
	return 0
}
