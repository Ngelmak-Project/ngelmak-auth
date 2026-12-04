package service

import (
	"auth.ngelmak.org/internal/service/email"
	"github.com/google/wire"
)

type ServiceModule struct {
}

func NewServiceModule() *ServiceModule {
	return &ServiceModule{}
}

var ServiceProviderSet = wire.NewSet(
	email.New,
	NewAccountService,
	NewAdminService,
	NewUserService,
	NewServiceModule,
)
