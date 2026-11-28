package entity

// User 是注册账号。
type User struct {
	Id           int64
	Nickname     string
	Avatar       string
	PasswordHash string
	Base
}
