module mem/system/1/core

go 1.25.0

require github.com/gofrs/flock v0.12.1

require github.com/yuin/goldmark v1.7.13 // indirect

require (
	golang.org/x/sys v0.22.0 // indirect
	mem/system/2/core v0.0.0
)

replace mem/system/2/core => ../../2/core
