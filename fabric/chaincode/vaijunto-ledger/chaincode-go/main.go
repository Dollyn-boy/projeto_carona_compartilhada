package main

import "github.com/hyperledger/fabric-contract-api-go/contractapi"

func main() {
	contract, err := contractapi.NewChaincode(&LedgerContract{})
	if err != nil {
		panic(err)
	}
	if err = contract.Start(); err != nil {
		panic(err)
	}
}
