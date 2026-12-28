package main

import (
	"reflect"
	"testing"
)

func TestDiscovery(t *testing.T) {
	cases := []struct {
		s    string
		want []Entry
	}{
		{"package demo\nobject Gen extends App {}\nobject Sim { def main(args: Array[String]): Unit = () }", []Entry{{2, "demo.Gen"}, {3, "demo.Sim"}}},
		{"package a\npackage b\nobject Main extends scala.App { val str=\"object Fake extends App\" }\n/* object Fake extends App */\nobject Nothing { def main(x:Int): Unit = () }", []Entry{{3, "a.b.Main"}}},
		{"package a {\n package b { object One { def main(xs: scala.Array[java.lang.String]): scala.Unit = () } }\n}\nobject Other extends App", []Entry{{2, "a.b.One"}, {4, "Other"}}},
		{"object Outer { object Inner extends App; def nested() = {def main(a: Array[String]): Unit = ()} }\nobject No { private def main(a: Array[String]): Unit = () }\nobject Wrong { def main(a: Array[String]): Int = 1 }", []Entry{}},
		{"object A extends App\nobject B extends App\nobject NotAMain { val s = \"\"\"object Evil extends App\"\"\" }", []Entry{{1, "A"}, {2, "B"}}},
		{"package demo\nobject Gen\n  extends App {\n }\nobject Sim {\n def main(\n args: Array[String]\n ): Unit=()\n}", []Entry{{2, "demo.Gen"}, {5, "demo.Sim"}}},
	}
	for _, c := range cases {
		got := discover(c.s)
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("source %s\ngot %#v want %#v", c.s, got, c.want)
		}
	}
}
