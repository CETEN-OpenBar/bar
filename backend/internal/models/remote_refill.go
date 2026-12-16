package models

import (
	"bar/autogen"
	"encoding/json"
)

type RemoteRefill struct {
	autogen.RemoteRefill
}

// ToJSON converts the model to JSON
func (o *RemoteRefill) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
