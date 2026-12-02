package jsoncodec

import (
	"io"
	"sync"

	jsonv2 "encoding/json/v2"

	"github.com/oapi-codegen/runtime"
)

// Codec mengarahkan seluruh encoding/decoding JSON oapi-codegen ke
// encoding/json/v2. UnmarshalRead dapat menolak member tak dikenal jika
// reader membawa penanda strict dari middleware.
type Codec struct{}

func (Codec) Marshal(v any) ([]byte, error) {
	return jsonv2.Marshal(v)
}

func (Codec) Unmarshal(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v)
}

func (Codec) MarshalWrite(w io.Writer, v any) error {
	return jsonv2.MarshalWrite(w, v)
}

func (Codec) UnmarshalRead(r io.Reader, v any) error {
	return jsonv2.UnmarshalRead(r, v)
}

var once sync.Once

// Install memasang codec process-wide. Panggil sekali dari main dan TestMain.
func Install() {
	once.Do(func() {
		runtime.SetJSONCodec(Codec{})
	})
}
