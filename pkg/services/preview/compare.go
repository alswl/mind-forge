package preview

import (
	"context"
	"fmt"
	"slices"

	"github.com/alswl/mind-forge/pkg/dal/preview"
	"github.com/alswl/mind-forge/pkg/services/build"
)

type Comparison struct {
	Path      string  `json:"path"`
	Base      Version `json:"base"`
	Target    Version `json:"target"`
	Identical bool    `json:"identical"`
	Blocks    []Block `json:"blocks"`
}

type Block struct {
	Kind       string  `json:"kind"`
	BaseHTML   *string `json:"base_html"`
	TargetHTML *string `json:"target_html"`
}

func (s *Source) Compare(ctx context.Context, base, target, resourcePrefix string) (Comparison, error) {
	commits, err := preview.Commits(ctx, s.root.Name())
	if err != nil {
		return Comparison{}, err
	}
	if !slices.Contains(commits, base) {
		return Comparison{}, fmt.Errorf("%w: base %q", ErrInvalidVersion, base)
	}
	if target != Worktree && !slices.Contains(commits, target) {
		return Comparison{}, fmt.Errorf("%w: target %q", ErrInvalidVersion, target)
	}
	before, err := s.historical(ctx, base)
	if err != nil {
		return Comparison{}, err
	}
	result := Comparison{Path: s.Path, Base: commitVersion(base), Target: commitVersion(target)}
	after := before
	switch {
	case target == Worktree:
		result.Target = worktreeVersion()
		after, err = s.worktree()
	case target != base:
		after, err = s.historical(ctx, target)
	}
	if err != nil {
		return Comparison{}, err
	}
	rewrite := s.rewrite(resourcePrefix)
	left, err := build.RenderHTMLBlocks(before, rewrite)
	if err != nil {
		return Comparison{}, err
	}
	right := left
	if before != after {
		right, err = build.RenderHTMLBlocks(after, rewrite)
		if err != nil {
			return Comparison{}, err
		}
	}
	result.Identical = slices.Equal(left, right)
	result.Blocks, err = compareBlocks(ctx, left, right)
	return result, err
}

func compareBlocks(ctx context.Context, left, right []string) ([]Block, error) {
	blocks := make([]Block, 0, max(len(left), len(right)))
	prefix := 0
	for prefix < min(len(left), len(right)) && left[prefix] == right[prefix] {
		blocks = append(blocks, Block{"retained", &left[prefix], &right[prefix]})
		prefix++
	}
	left, right = left[prefix:], right[prefix:]
	suffix := 0
	for suffix < min(len(left), len(right)) && left[len(left)-1-suffix] == right[len(right)-1-suffix] {
		suffix++
	}
	m, n := len(left)-suffix, len(right)-suffix
	const maxCells = 4_000_000
	if m != 0 && n != 0 && (m+1 > maxCells/(n+1)) {
		return nil, ErrTooComplex
	}
	if m != 0 && n != 0 {
		// Match exact rendered blocks in reading order with a longest common
		// subsequence. Pair the unmatched blocks between consecutive matches.
		width := n + 1
		lengths := make([]int32, (m+1)*width)
		for i := m - 1; i >= 0; i-- {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for j := n - 1; j >= 0; j-- {
				k := i*width + j
				if left[i] == right[j] {
					lengths[k] = 1 + lengths[k+width+1]
				} else {
					lengths[k] = max(lengths[k+width], lengths[k+1])
				}
			}
		}
		i, j, startI, startJ := 0, 0, 0, 0
		for i < m && j < n {
			switch {
			case left[i] == right[j]:
				blocks = appendChanges(blocks, left[startI:i], right[startJ:j])
				blocks = append(blocks, Block{"retained", &left[i], &right[j]})
				i, j = i+1, j+1
				startI, startJ = i, j
			case lengths[(i+1)*width+j] >= lengths[i*width+j+1]:
				i++
			default:
				j++
			}
		}
		blocks = appendChanges(blocks, left[startI:m], right[startJ:n])
	} else {
		blocks = appendChanges(blocks, left[:m], right[:n])
	}
	for i := range suffix {
		blocks = append(blocks, Block{"retained", &left[m+i], &right[n+i]})
	}
	return blocks, ctx.Err()
}

func appendChanges(blocks []Block, left, right []string) []Block {
	paired := min(len(left), len(right))
	for i := range paired {
		blocks = append(blocks, Block{"modified", &left[i], &right[i]})
	}
	for i := paired; i < len(left); i++ {
		blocks = append(blocks, Block{"deleted", &left[i], nil})
	}
	for i := paired; i < len(right); i++ {
		blocks = append(blocks, Block{"added", nil, &right[i]})
	}
	return blocks
}
