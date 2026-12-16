package models

import (
	"bar/autogen"
	"encoding/json"
)

type Item struct {
	autogen.Item

	CreatedAt int64 `json:"created_at"`
}

// ToJSON converts the model to JSON
func (o *Item) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
