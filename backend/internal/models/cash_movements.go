package models

import (
	"bar/autogen"
	"encoding/json"
)

type CashMovement struct {
	autogen.CashMovement
}

// ToJSON converts the model to JSON
func (o *CashMovement) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
