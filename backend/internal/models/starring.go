package models

import (
	"bar/autogen"
	"encoding/json"
)

type Starring struct {
	autogen.Starring
}

// ToJSON converts the model to JSON
func (o *Starring) ToJSON() []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}
