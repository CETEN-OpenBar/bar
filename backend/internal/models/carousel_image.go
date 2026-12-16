package models

import (
	"bar/autogen"
	"encoding/json"
)

type CarouselImage struct {
	autogen.CarouselImage

	CreatedAt int64 `json:"created_at"`
}

// ToJSON converts the model to JSON
func (o *CarouselImage) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
