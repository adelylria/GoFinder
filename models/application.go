package models

type Application struct {
	ID       string // estable entre búsquedas: el mismo programa conserva su ID
	Name     string
	Exec     string
	Args     string   // argumentos del acceso directo
	Launch   string   // lo que se abre en lugar de Exec: acceso directo, app de Windows o URL de un juego
	Aliases  []string // otros nombres por los que se puede buscar
	Icon     string
	IconPath string
}
