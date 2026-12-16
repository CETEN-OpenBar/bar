package models

import (
	"bar/autogen"
	"encoding/json"
)

type Transaction struct {
	autogen.Transaction
}

// ToJSON converts the model to JSON
func (o *Transaction) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
