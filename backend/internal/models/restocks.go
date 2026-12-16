package models

import (
	"bar/autogen"
	"encoding/json"
)

type Restock struct {
	autogen.Restock
}

// ToJSON converts the model to JSON
func (o *Restock) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
