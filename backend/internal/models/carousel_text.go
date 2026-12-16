package models

import (
	"bar/autogen"
	"encoding/json"
)

type CarouselText struct {
	autogen.CarouselText

	CreatedAt int64 `json:"created_at"`
}

// ToJSON converts the model to JSON
func (o *CarouselText) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
