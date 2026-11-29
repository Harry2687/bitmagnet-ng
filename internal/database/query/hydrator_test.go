package query

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testRoot struct {
	ID    int
	SubID int
	Label string
}

type testSub struct {
	ID    int
	Label string
}

type stubHasOneHydrator struct {
	subs        []testSub
	mustSucceed bool
}

func (stubHasOneHydrator) RootToSubID(root testRoot) (int, bool) {
	return root.SubID, true
}

func (s stubHasOneHydrator) GetSubs(context.Context, DBContext, []int) ([]testSub, error) {
	return s.subs, nil
}

func (stubHasOneHydrator) SubID(sub testSub) int {
	return sub.ID
}

func (stubHasOneHydrator) Hydrate(root *testRoot, sub testSub) {
	root.Label = sub.Label
}

func (s stubHasOneHydrator) MustSucceed() bool {
	return s.mustSucceed
}

func TestHydrateHasOne_DropsMissingRequiredRowsInsteadOfFailing(t *testing.T) {
	t.Parallel()

	roots := []testRoot{
		{ID: 1, SubID: 10},
		{ID: 2, SubID: 20},
		{ID: 3, SubID: 30},
	}
	cbCtx := callbackContext{
		Mutex:   &sync.Mutex{},
		dropped: make(map[int]bool),
	}
	h := stubHasOneHydrator{
		subs: []testSub{
			{ID: 10, Label: "ten"},
			{ID: 30, Label: "thirty"},
		},
		mustSucceed: true,
	}

	err := hydrateHasOne(t.Context(), cbCtx, h, roots)
	require.NoError(t, err)
	assert.Equal(t, "ten", roots[0].Label)
	assert.Equal(t, "thirty", roots[2].Label)
	assert.Equal(t, map[int]bool{1: true}, cbCtx.dropped)
}
