package models

import (
	"bar/autogen"
	"encoding/json"
)

type Category struct {
	autogen.Category

	CreatedAt int64 `json:"created_at"`
}

// ToJSON converts the model to JSON
func (o *Category) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
