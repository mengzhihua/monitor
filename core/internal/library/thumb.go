package library

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"path/filepath"
	"strings"
)

const (
	thumbEdge    = 240
	maxThumbRead = 32 << 20
)

func Thumb(dir, rel string) ([]byte, string, error) {
	if classify(rel) != "photo" {
		return nil, "", errors.New("仅支持照片缩略图")
	}
	file, info, _, err := Open(dir, rel)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	if info.Size() > maxThumbRead {
		return nil, "", errors.New("图片过大，无法生成缩略图")
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxThumbRead+1))
	if err != nil {
		return nil, "", err
	}
	img, err := decodePhoto(raw, rel)
	if err != nil {
		return nil, "", err
	}
	scaled := scale(img, thumbEdge)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: 80}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}

func decodePhoto(raw []byte, name string) (image.Image, error) {
	reader := bytes.NewReader(raw)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg":
		return jpeg.Decode(reader)
	case ".png":
		return png.Decode(reader)
	case ".gif":
		return gif.Decode(reader)
	}
	img, _, err := image.Decode(reader)
	return img, err
}

func scale(src image.Image, max int) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= max && height <= max {
		return src
	}
	if width >= height {
		height = height * max / width
		width = max
	} else {
		width = width * max / height
		height = max
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		sy := bounds.Min.Y + y*bounds.Dy()/height
		for x := 0; x < width; x++ {
			sx := bounds.Min.X + x*bounds.Dx()/width
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}
