package orderbook

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLevelTreeMatchesSortedSlice(t *testing.T) {
	for seed := range uint64(500) {
		random := rand.New(rand.NewPCG(seed, 50))
		tree := levelTree{}
		keys := []int64{}
		levels := map[int64]*PriceLevel{}
		for step := range 400 {
			key := int64(random.IntN(100) - 50)
			at, found := slices.BinarySearch(keys, key)
			if random.IntN(5) < 3 {
				levels[key] = &PriceLevel{}
				tree.insert(key, levels[key])
				if !found {
					keys = slices.Insert(keys, at, key)
				}
			} else {
				tree.remove(key)
				if found {
					keys = slices.Delete(keys, at, at+1)
				}
			}
			got := []int64{}
			for _, node := range tree.nodes() {
				got = append(got, node.key)
				if node.level != levels[node.key] {
					t.Fatalf("seed %d step %d: key %d holds another level", seed, step, node.key)
				}
			}
			if !slices.Equal(got, keys) || tree.len() != len(keys) {
				t.Fatalf("seed %d step %d: keys = %v, want %v", seed, step, got, keys)
			}
			if err := checkBalance(tree.root); err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
		}
	}
}

func TestLevelTreeStaysShallow(t *testing.T) {
	tree := levelTree{}
	for key := range int64(1 << 16) {
		tree.insert(key, &PriceLevel{})
	}
	if got := height(tree.root); got > 24 {
		t.Fatalf("height = %d", got)
	}
}

func TestLevelTreeWalkStopsEarly(t *testing.T) {
	tree := levelTree{}
	for key := range int64(10) {
		tree.insert(key, &PriceLevel{})
	}
	visited := 0
	tree.walk(func(key int64, _ *PriceLevel) bool {
		visited++
		return key < 2
	})
	if visited != 3 {
		t.Fatalf("visited = %d, want 3", visited)
	}
}
