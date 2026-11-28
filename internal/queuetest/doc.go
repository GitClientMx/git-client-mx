// Package queuetest bewaakt scripts/queue-test.sh, het testcommando van de merge queue, met nepversies van go, npm, npx en golangci-lint. Het
// script besluit of de frontendfasen worden overgeslagen; een fout daarin laat een rode frontend ongezien door de poort, dus het besluit is
// getest in plaats van vertrouwd. Het pakket heeft alleen tests.
package queuetest
