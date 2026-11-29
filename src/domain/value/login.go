package value

// LoginParam 是登录入参。
type LoginParam struct {
	Account  string
	Password string
}

// RegisterParam 是注册入参。
type RegisterParam struct {
	Nickname   string
	Password   string
	InviteCode string
}

// LoginResult 是注册或登录成功后返回的会话信息与当前视图。
type LoginResult struct {
	UserId int64
	Token  string
	Avatar string
	Table  *TableView
}
