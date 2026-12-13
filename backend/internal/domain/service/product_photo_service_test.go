package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const photoTestOrg = "org-1"

var photoTestNow = time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)

type fakeProductReader struct {
	products map[string]*dto.Product
	err      error
	calls    int
}

func (f *fakeProductReader) GetProductByID(_ context.Context, id string, _ dto.UserDomain) (*dto.Product, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	p, ok := f.products[id]
	if !ok {
		return nil, domainError.ErrProductNotFound
	}
	copied := *p
	return &copied, nil
}

type photoServiceRig struct {
	svc       *ProductPhotoService
	reader    *fakeProductReader
	repo      *mocks.MockProductRepository
	storage   *mocks.MockStorageClient
	processor *mocks.MockPhotoProcessor
	ctx       context.Context
}

func newPhotoServiceRig(t *testing.T, products ...*dto.Product) *photoServiceRig {
	reader := &fakeProductReader{products: map[string]*dto.Product{}}
	for _, p := range products {
		reader.products[p.ID] = p
	}
	r := &photoServiceRig{
		reader:    reader,
		repo:      mocks.NewMockProductRepository(t),
		storage:   mocks.NewMockStorageClient(t),
		processor: mocks.NewMockPhotoProcessor(t),
		ctx:       tenant.WithOrg(context.Background(), photoTestOrg),
	}
	r.svc = NewProductPhotoService(reader, r.repo, r.storage, r.processor)
	r.svc.now = func() time.Time { return photoTestNow }
	return r
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func photoProduct(id string, key *string) *dto.Product {
	return &dto.Product{ID: id, Name: "Bandeja", AvailableToAgent: true, PhotoKey: key}
}

func strp(s string) *string { return &s }

var jpegCopies = dto.ProductPhotoCopies{Display: []byte("display"), Thumb: []byte("thumb"), OriginalType: "image/jpeg"}

func TestProductPhotoService_Upload_StoresOriginalAndCopiesAndSetsKey(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", nil))
	data := []byte("original-bytes")
	key := sha(data)
	prefix := photoTestOrg + "/products/" + key + "/"
	r.processor.EXPECT().Process(data).Return(jpegCopies, nil)
	mock.InOrder(
		r.storage.EXPECT().Upload(r.ctx, prefix+"original.jpg", data, "image/jpeg").Return(nil).Call,
		r.storage.EXPECT().Upload(r.ctx, prefix+"display.jpg", jpegCopies.Display, "image/jpeg").Return(nil).Call,
		r.storage.EXPECT().Upload(r.ctx, prefix+"thumb.jpg", jpegCopies.Thumb, "image/jpeg").Return(nil).Call,
		r.repo.EXPECT().SetPhotoKey(r.ctx, "p1", &key, photoTestNow).Return(nil).Call,
	)

	got, err := r.svc.Upload(r.ctx, "p1", data, dto.UserDomain{})

	require.NoError(t, err)
	assert.Equal(t, "p1", got.ID)
}

func TestProductPhotoService_Upload_PNGOriginal(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", nil))
	data := []byte("png-bytes")
	prefix := photoTestOrg + "/products/" + sha(data) + "/"
	copies := jpegCopies
	copies.OriginalType = "image/png"
	r.processor.EXPECT().Process(data).Return(copies, nil)
	r.storage.EXPECT().Upload(r.ctx, prefix+"original.png", data, "image/png").Return(nil)
	r.storage.EXPECT().Upload(r.ctx, prefix+"display.jpg", copies.Display, "image/jpeg").Return(nil)
	r.storage.EXPECT().Upload(r.ctx, prefix+"thumb.jpg", copies.Thumb, "image/jpeg").Return(nil)
	r.repo.EXPECT().SetPhotoKey(r.ctx, "p1", mock.Anything, photoTestNow).Return(nil)

	_, err := r.svc.Upload(r.ctx, "p1", data, dto.UserDomain{})

	require.NoError(t, err)
}

func TestProductPhotoService_Upload_KeyIsSHA256OfBytes(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", nil), photoProduct("p2", nil))
	same, other := []byte("same"), []byte("other")
	r.processor.EXPECT().Process(mock.Anything).Return(jpegCopies, nil)
	r.storage.EXPECT().Upload(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	var keys []string
	r.repo.EXPECT().SetPhotoKey(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Run(func(_ context.Context, _ string, key *string, _ time.Time) { keys = append(keys, *key) }).Return(nil)

	for _, call := range []struct {
		id   string
		data []byte
	}{{"p1", same}, {"p2", same}, {"p1", other}} {
		_, err := r.svc.Upload(r.ctx, call.id, call.data, dto.UserDomain{})
		require.NoError(t, err)
	}

	require.Len(t, keys, 3)
	assert.Equal(t, sha(same), keys[0])
	assert.Equal(t, keys[0], keys[1])
	assert.NotEqual(t, keys[0], keys[2])
}

func TestProductPhotoService_Upload_ProcessErrorStoresNothing(t *testing.T) {
	for _, procErr := range []error{
		domainError.ErrPhotoTooLarge, domainError.ErrPhotoUnsupportedType,
		domainError.ErrPhotoUnreadable, domainError.ErrPhotoDimensionsTooLarge,
	} {
		t.Run(procErr.Error(), func(t *testing.T) {
			r := newPhotoServiceRig(t, photoProduct("p1", nil))
			r.processor.EXPECT().Process(mock.Anything).Return(dto.ProductPhotoCopies{}, procErr)

			_, err := r.svc.Upload(r.ctx, "p1", []byte("x"), dto.UserDomain{})

			assert.ErrorIs(t, err, procErr)
		})
	}
}

func TestProductPhotoService_Upload_StorageErrorDoesNotSetKey(t *testing.T) {
	for failing := 0; failing < 3; failing++ {
		t.Run([]string{"original", "display", "thumb"}[failing], func(t *testing.T) {
			r := newPhotoServiceRig(t, photoProduct("p1", nil))
			r.processor.EXPECT().Process(mock.Anything).Return(jpegCopies, nil)
			boom := errors.New("s3 down")
			for i := 0; i <= failing; i++ {
				var ret error
				if i == failing {
					ret = boom
				}
				r.storage.EXPECT().Upload(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(ret).Once()
			}

			_, err := r.svc.Upload(r.ctx, "p1", []byte("x"), dto.UserDomain{})

			assert.ErrorIs(t, err, boom)
		})
	}
}

func TestProductPhotoService_Upload_ProductNotFound(t *testing.T) {
	r := newPhotoServiceRig(t)

	_, err := r.svc.Upload(r.ctx, "missing", []byte("x"), dto.UserDomain{})

	assert.ErrorIs(t, err, domainError.ErrProductNotFound)
}

func TestProductPhotoService_Remove_ClearsKey(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", strp("k")))
	r.repo.EXPECT().SetPhotoKey(r.ctx, "p1", (*string)(nil), photoTestNow).Return(nil)

	require.NoError(t, r.svc.Remove(r.ctx, "p1", dto.UserDomain{}))
}

func TestProductPhotoService_Remove_NoPhotoSucceeds(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", nil))
	r.repo.EXPECT().SetPhotoKey(r.ctx, "p1", (*string)(nil), photoTestNow).Return(nil)

	require.NoError(t, r.svc.Remove(r.ctx, "p1", dto.UserDomain{}))
}

func TestProductPhotoService_DisplayURL_PresignsDisplayFor15Minutes(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", strp("abc")))
	r.storage.EXPECT().GetPresignedURL(r.ctx, photoTestOrg+"/products/abc/display.jpg", 15*time.Minute).
		Return("https://bucket/x?sig", nil)

	got, err := r.svc.DisplayURL(r.ctx, "p1", dto.UserDomain{})

	require.NoError(t, err)
	assert.Equal(t, "https://bucket/x?sig", got.URL)
	assert.Equal(t, photoTestNow.Add(15*time.Minute), got.ExpiresAt)
}

func TestProductPhotoService_ThumbURL_PresignsThumb(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", strp("abc")))
	r.storage.EXPECT().GetPresignedURL(r.ctx, photoTestOrg+"/products/abc/thumb.jpg", 15*time.Minute).
		Return("https://bucket/t?sig", nil)

	got, err := r.svc.ThumbURL(r.ctx, "p1", dto.UserDomain{})

	require.NoError(t, err)
	assert.Equal(t, "https://bucket/t?sig", got)
}

func TestProductPhotoService_DisplayURL_NoPhoto(t *testing.T) {
	r := newPhotoServiceRig(t, photoProduct("p1", nil))

	_, err := r.svc.DisplayURL(r.ctx, "p1", dto.UserDomain{})

	assert.ErrorIs(t, err, domainError.ErrProductHasNoPhoto)
}

func TestProductPhotoService_DisplayURL_HiddenFromAgentIsNotFound(t *testing.T) {
	r := newPhotoServiceRig(t)
	r.reader.err = domainError.ErrProductNotFound

	_, err := r.svc.DisplayURL(r.ctx, "p1", dto.UserDomain{})

	assert.ErrorIs(t, err, domainError.ErrProductNotFound)
}

func TestProductPhotoService_ThumbForNode_DownloadsOwnOrganization(t *testing.T) {
	r := newPhotoServiceRig(t)
	key := sha([]byte("x"))
	r.repo.EXPECT().HasLivePhotoKey(r.ctx, key).Return(true, nil)
	r.storage.EXPECT().Download(r.ctx, photoTestOrg+"/products/"+key+"/thumb.jpg").Return([]byte("jpeg"), nil)

	got, err := r.svc.ThumbForNode(r.ctx, key)

	require.NoError(t, err)
	assert.Equal(t, []byte("jpeg"), got)
}

func TestProductPhotoService_ThumbForNode_OtherOrganizationIsNoPhoto(t *testing.T) {
	r := newPhotoServiceRig(t)
	key := sha([]byte("x"))
	r.repo.EXPECT().HasLivePhotoKey(r.ctx, key).Return(false, nil)

	_, err := r.svc.ThumbForNode(r.ctx, key)

	assert.ErrorIs(t, err, domainError.ErrProductHasNoPhoto)
}

func TestProductPhotoService_ThumbForNode_MalformedKeyIsNoPhoto(t *testing.T) {
	r := newPhotoServiceRig(t)

	_, err := r.svc.ThumbForNode(r.ctx, "../../x")

	assert.ErrorIs(t, err, domainError.ErrProductHasNoPhoto)
}
