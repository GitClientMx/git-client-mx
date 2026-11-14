// Voor elke test een lege localStorage: keuzes die de app onthoudt (thema, witruimte, open tabs)
// mogen niet van de ene test naar de andere lekken.
beforeEach(() => localStorage.clear());
