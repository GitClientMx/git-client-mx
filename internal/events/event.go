package events

// Notifier stuurt een event naar de frontend. In de app is dat Wails; in tests een nep-versie.
//
// Roep Emit niet zelf aan met een losse naam: gebruik de definitie van het event (zoals SyncProgressEvent.Emit), die naam en
// type van de data bij elkaar houdt.
type Notifier interface {
	Emit(name string, data any)
}

// Event is de definitie van een event met data van type T: wie het stuurt, kan alleen data van dat type meegeven. Wails
// weigert bij het versturen data van een ander type dan waarmee de naam geregistreerd is; de test in events/wails houdt de
// definitie en de registratie gelijk, zodat dat niet pas in de draaiende app blijkt.
type Event[T any] struct {
	name string
}

// Define maakt de definitie van het event met deze naam en data van type T. Elke naam hoort precies één definitie te hebben.
func Define[T any](name string) Event[T] {
	return Event[T]{name: name}
}

// Name is de naam van het event, zoals de frontend hem kent.
func (e Event[T]) Name() string {
	return e.name
}

// Emit stuurt het event met data naar de frontend. Zonder notifier gebeurt er niets.
func (e Event[T]) Emit(notifier Notifier, data T) {
	if notifier == nil {
		return
	}

	notifier.Emit(e.name, data)
}

// Signal is de definitie van een event zonder data: het zegt alleen dat er iets gebeurd is.
type Signal struct {
	name string
}

// DefineSignal maakt de definitie van het event zonder data met deze naam.
func DefineSignal(name string) Signal {
	return Signal{name: name}
}

// Name is de naam van het event, zoals de frontend hem kent.
func (s Signal) Name() string {
	return s.name
}

// Emit stuurt het event naar de frontend. Zonder notifier gebeurt er niets.
func (s Signal) Emit(notifier Notifier) {
	if notifier == nil {
		return
	}

	notifier.Emit(s.name, nil)
}
