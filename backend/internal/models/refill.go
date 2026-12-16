package models

import (
	"bar/autogen"
	"encoding/json"
)

type Refill struct {
	autogen.Refill

	CreatedAt int64 `json:"created_at"`
}

// ToJSON converts the model to JSON
func (o *Refill) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
