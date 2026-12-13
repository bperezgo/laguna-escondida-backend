package error

import "errors"

var (
	ErrPhotoTooLarge           = errors.New("the photo is larger than 5 MB")
	ErrPhotoUnsupportedType    = errors.New("the photo must be a JPEG or PNG image")
	ErrPhotoUnreadable         = errors.New("the photo could not be read")
	ErrPhotoDimensionsTooLarge = errors.New("the photo is larger than 8000 pixels on a side or 40 megapixels")
	ErrProductHasNoPhoto       = errors.New("product has no photo")
)
