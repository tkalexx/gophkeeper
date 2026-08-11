package domain

import "errors"

var (
	// ErrNotFound возвращается, если сущность не найдена.
	ErrNotFound = errors.New("not found")
	// ErrConflict возвращается при конфликте ревизий или дублировании идентификаторов.
	ErrConflict = errors.New("conflict")
	// ErrUnauthorized возвращается при ошибке аутентификации.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalidArgument возвращается при некорректных входных данных.
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrAlreadyExists возвращается при создании дубликата пользователя или записи.
	ErrAlreadyExists = errors.New("already exists")
)
