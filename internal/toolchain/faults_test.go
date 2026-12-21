package toolchain

import (
	"reflect"
	"strings"
	"testing"
)

const dotnetTrace = `info: Microsoft.Hosting.Lifetime[0]
      Now listening on: http://localhost:5000
Unhandled exception. System.NullReferenceException: Object reference not set to an instance of an object.
   at Shop.Api.Pricing.Vat(Order o) in C:\src\Shop.Api\Pricing.cs:line 42
   at Shop.Api.Program.<Main>$(String[] args) in C:\src\Shop.Api\Program.cs:line 12
--- End of stack trace from previous location ---
   at System.Threading.Tasks.Task.Run()
`

func TestFaults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		output string
		want   []Fault
	}{
		{
			name:   "dotnet",
			output: dotnetTrace,
			want: []Fault{{
				Language: LangDotNet, Count: 1,
				Message: "Unhandled exception. System.NullReferenceException: Object reference not set to an instance of an object.",
				Frames: []Frame{
					{Function: "Shop.Api.Pricing.Vat(Order o)", File: `C:\src\Shop.Api\Pricing.cs`, Line: 42},
					{Function: "Shop.Api.Program.<Main>$(String[] args)", File: `C:\src\Shop.Api\Program.cs`, Line: 12},
					{Function: "System.Threading.Tasks.Task.Run()"},
				},
			}},
		},
		{
			name:   "dezelfde fout twee keer telt op",
			output: dotnetTrace + "request 2\n" + dotnetTrace,
			want: []Fault{{
				Language: LangDotNet, Count: 2,
				Message: "Unhandled exception. System.NullReferenceException: Object reference not set to an instance of an object.",
				Frames: []Frame{
					{Function: "Shop.Api.Pricing.Vat(Order o)", File: `C:\src\Shop.Api\Pricing.cs`, Line: 42},
					{Function: "Shop.Api.Program.<Main>$(String[] args)", File: `C:\src\Shop.Api\Program.cs`, Line: 12},
					{Function: "System.Threading.Tasks.Task.Run()"},
				},
			}},
		},
		{
			name: "java met oorzaak",
			output: "Exception in thread \"main\" java.lang.IllegalStateException: cart is empty\n" +
				"\tat shop.Cart.total(Cart.java:42)\n" +
				"\tat java.base/jdk.internal.reflect.NativeMethodAccessorImpl.invoke0(Native Method)\n" +
				"Caused by: java.lang.ArithmeticException: / by zero\n" +
				"\tat shop.Price.divide(Price.java:3)\n" +
				"\t... 2 more\n" +
				"BUILD FAILED\n",
			want: []Fault{{
				Language: LangJVM, Count: 1,
				Message: `Exception in thread "main" java.lang.IllegalStateException: cart is empty`,
				Frames: []Frame{
					{Function: "shop.Cart.total", File: "Cart.java", Line: 42},
					{Function: "java.base/jdk.internal.reflect.NativeMethodAccessorImpl.invoke0"},
					{Function: "shop.Price.divide", File: "Price.java", Line: 3},
				},
			}},
		},
		{
			name: "go panic",
			output: "panic: runtime error: index out of range [3] with length 3\n\n" +
				"goroutine 1 [running]:\n" +
				"main.total({0xc000012345, 0x3, 0x3})\n\t/home/dev/shop/cart.go:14 +0x1d\n" +
				"main.main()\n\t/home/dev/shop/main.go:8 +0x25\n" +
				"exit status 2\n",
			want: []Fault{{
				Language: LangGo, Count: 1, Message: "panic: runtime error: index out of range [3] with length 3",
				Frames: []Frame{
					{Function: "main.total", File: "/home/dev/shop/cart.go", Line: 14},
					{Function: "main.main", File: "/home/dev/shop/main.go", Line: 8},
				},
			}},
		},
		{
			name: "python, binnenste plek eerst",
			output: "Traceback (most recent call last):\n" +
				"  File \"/app/shop/cli.py\", line 9, in <module>\n    main()\n" +
				"  File \"/app/shop/cart.py\", line 4, in total\n    return items[0].price\n           ~~~~~^^^\n" +
				"IndexError: list index out of range\n",
			want: []Fault{{
				Language: LangPython, Count: 1, Message: "IndexError: list index out of range",
				Frames: []Frame{
					{Function: "total", File: "/app/shop/cart.py", Line: 4},
					{Function: "<module>", File: "/app/shop/cli.py", Line: 9},
				},
			}},
		},
		{
			name: "rust sinds 1.73 en daarvoor",
			output: "thread 'main' panicked at src/cart.rs:4:5:\nattempt to divide by zero\n" +
				"note: run with `RUST_BACKTRACE=1` environment variable to display a backtrace\n" +
				"thread 'worker' panicked at 'index out of bounds', src/queue.rs:10:9\n",
			want: []Fault{
				{Language: LangRust, Count: 1, Message: "attempt to divide by zero", Frames: []Frame{{File: "src/cart.rs", Line: 4}}},
				{Language: LangRust, Count: 1, Message: "index out of bounds", Frames: []Frame{{File: "src/queue.rs", Line: 10}}},
			},
		},
		{
			name: "node met kleur en CRLF",
			output: "/app/src/cart.js:12\r\n  return items[0].price;\r\n                  ^\r\n\r\n" +
				"\x1b[31mTypeError: Cannot read properties of undefined (reading 'price')\x1b[39m\r\n" +
				"    at total (/app/src/cart.js:12:19)\r\n" +
				"    at C:\\app\\src\\index.js:3:1\r\n",
			want: []Fault{{
				Language: LangNode, Count: 1, Message: "TypeError: Cannot read properties of undefined (reading 'price')",
				Frames: []Frame{
					{Function: "total", File: "/app/src/cart.js", Line: 12},
					{File: `C:\app\src\index.js`, Line: 3},
				},
			}},
		},
		{
			name: "geen stack is geen fout",
			output: "Error: listen EADDRINUSE: address already in use :::5173\n" +
				"panic: no goroutine follows\n" +
				"Traceback (most recent call last):\n" +
				"error[E0308]: mismatched types\n" +
				"  at least one line in prose\n",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Faults(tt.output); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Faults =\n%+v\nwil\n%+v", got, tt.want)
			}
		})
	}
}

func TestFaultsLimits(t *testing.T) {
	t.Parallel()

	var deep strings.Builder
	deep.WriteString("java.lang.StackOverflowError: " + strings.Repeat("x", 2*maxMessage) + "\n")
	for range maxFrames + 5 {
		deep.WriteString("\tat shop.Loop.again(Loop.java:1)\n")
	}
	got := Faults(deep.String())
	if len(got) != 1 || len(got[0].Frames) != maxFrames || len([]rune(got[0].Message)) != maxMessage+1 {
		t.Fatalf("Faults = %d fouten, %d regels stack, melding %d tekens", len(got), len(got[0].Frames), len([]rune(got[0].Message)))
	}

	var many strings.Builder
	for i := range maxFaults + 10 {
		many.WriteString("thread 'main' panicked at src/a.rs:1:1:\nfault " + string(rune('A'+i%26)) + strings.Repeat("!", i) + "\n\n")
	}
	if got := Faults(many.String()); len(got) != maxFaults {
		t.Errorf("Faults gaf %d fouten, wil hoogstens %d", len(got), maxFaults)
	}
}
