module benchmark/chirper/goapp

go 1.27.0

require (
	github.com/deonthomasgy/laravel-go v0.1.0
	github.com/go-sql-driver/mysql v1.10.1
)

require filippo.io/edwards25519 v1.2.0 // indirect

replace github.com/deonthomasgy/laravel-go => ../../..
