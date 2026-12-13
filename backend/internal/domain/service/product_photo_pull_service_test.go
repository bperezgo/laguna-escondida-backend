package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"laguna-escondida/backend/internal/domain/ports/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type photoPullRig struct {
	svc    *ProductPhotoPullService
	keys   *mocks.MockProductPhotoKeyLister
	client *mocks.MockSyncProductPhotoClient
	store  *mocks.MockProductPhotoStore
	ctx    context.Context
}

func newPhotoPullRig(t *testing.T) *photoPullRig {
	r := &photoPullRig{
		keys:   mocks.NewMockProductPhotoKeyLister(t),
		client: mocks.NewMockSyncProductPhotoClient(t),
		store:  mocks.NewMockProductPhotoStore(t),
		ctx:    context.Background(),
	}
	r.svc = NewProductPhotoPullService(r.keys, r.client, r.store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.store.EXPECT().RemoveTemps().Return(nil).Maybe()
	return r
}

func photoKeyOf(c string) string { return strings.Repeat(c, 64) }

func TestProductPhotoPullService_Pull_DownloadsMissing(t *testing.T) {
	r := newPhotoPullRig(t)
	r.keys.EXPECT().ListLivePhotoKeys(r.ctx).Return([]string{photoKeyOf("a"), photoKeyOf("b")}, nil)
	r.store.EXPECT().Has(photoKeyOf("a")).Return(true)
	r.store.EXPECT().Has(photoKeyOf("b")).Return(false)
	r.client.EXPECT().Fetch(r.ctx, photoKeyOf("b")).Return([]byte("jpeg"), nil)
	r.store.EXPECT().Write(photoKeyOf("b"), []byte("jpeg")).Return(nil)
	r.store.EXPECT().Keys().Return([]string{photoKeyOf("a"), photoKeyOf("b")}, nil)

	res, err := r.svc.Pull(r.ctx)

	require.NoError(t, err)
	assert.Equal(t, 1, res.Downloaded)
	assert.Zero(t, res.Failed)
	assert.Zero(t, res.Removed)
}

func TestProductPhotoPullService_Pull_FetchErrorContinues(t *testing.T) {
	r := newPhotoPullRig(t)
	r.keys.EXPECT().ListLivePhotoKeys(r.ctx).Return([]string{photoKeyOf("b"), photoKeyOf("a")}, nil)
	r.store.EXPECT().Has(mock.Anything).Return(false)
	r.client.EXPECT().Fetch(r.ctx, photoKeyOf("a")).Return(nil, assert.AnError)
	r.client.EXPECT().Fetch(r.ctx, photoKeyOf("b")).Return([]byte("jpeg"), nil)
	r.store.EXPECT().Write(photoKeyOf("b"), []byte("jpeg")).Return(nil)
	r.store.EXPECT().Keys().Return([]string{photoKeyOf("b")}, nil)

	res, err := r.svc.Pull(r.ctx)

	require.NoError(t, err)
	assert.Equal(t, 1, res.Failed)
	assert.Equal(t, 1, res.Downloaded)
}

func TestProductPhotoPullService_Pull_RemovesUnusedFiles(t *testing.T) {
	r := newPhotoPullRig(t)
	r.keys.EXPECT().ListLivePhotoKeys(r.ctx).Return([]string{photoKeyOf("a")}, nil)
	r.store.EXPECT().Has(photoKeyOf("a")).Return(true)
	r.store.EXPECT().Keys().Return([]string{photoKeyOf("a"), photoKeyOf("c")}, nil)
	r.store.EXPECT().Remove(photoKeyOf("c")).Return(nil)

	res, err := r.svc.Pull(r.ctx)

	require.NoError(t, err)
	assert.Equal(t, 1, res.Removed)
}

func TestProductPhotoPullService_Pull_CapsDownloadsAt50(t *testing.T) {
	r := newPhotoPullRig(t)
	wanted := make([]string, 60)
	for i := range wanted {
		wanted[59-i] = fmt.Sprintf("%064x", i)
	}
	r.keys.EXPECT().ListLivePhotoKeys(r.ctx).Return(wanted, nil)
	r.store.EXPECT().Has(mock.Anything).Return(false)
	var fetched []string
	r.client.EXPECT().Fetch(r.ctx, mock.Anything).
		Run(func(_ context.Context, k string) { fetched = append(fetched, k) }).Return([]byte("jpeg"), nil)
	r.store.EXPECT().Write(mock.Anything, mock.Anything).Return(nil)
	r.store.EXPECT().Keys().Return(nil, nil)

	res, err := r.svc.Pull(r.ctx)

	require.NoError(t, err)
	assert.Equal(t, 50, res.Downloaded)
	require.Len(t, fetched, 50)
	assert.Equal(t, fmt.Sprintf("%064x", 0), fetched[0])
	assert.Equal(t, fmt.Sprintf("%064x", 49), fetched[49])
}

func TestProductPhotoPullService_Pull_ListErrorReturnsError(t *testing.T) {
	r := newPhotoPullRig(t)
	r.keys.EXPECT().ListLivePhotoKeys(r.ctx).Return(nil, assert.AnError)

	_, err := r.svc.Pull(r.ctx)

	assert.ErrorIs(t, err, assert.AnError)
}
