module example

go 1.26.3

require github.com/JaimeMaertz/hp663x v0.1.1

require github.com/JaimeMaertz/gpib v0.1.1 // indirect

// The example builds against this repository's own code.
replace github.com/JaimeMaertz/hp663x => ../..
