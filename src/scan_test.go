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

func TestScala3EntryDiscovery(t *testing.T) {
	cases := []struct {
		s    string
		want []Entry
	}{
		{"package p:\n  object AppOne extends App:\n    println(\"app\")\n  object Plain:\n    def main(args: Array[String]): Unit =\n      println(args.mkString)\n  @main\n  def hello(name: String): Unit = println(name)\n  @scala.main def flags(n: Int, flag: Boolean): Unit = ()\n  @main def many(args: String*): Unit = ()\n  @main def zero = println(\"zero\")\n", []Entry{{2, "p.AppOne"}, {4, "p.Plain"}, {8, "p.hello"}, {9, "p.flags"}, {10, "p.many"}, {11, "p.zero"}}},
		{"@deprecated(\"legacy\", \"1\") object Legacy extends App\n", []Entry{{1, "Legacy"}}},
		{"object Outer:\n    val x=1\n  object Fake extends App\n@main def actual(): Unit = ()", []Entry{{4, "actual"}}},
		{"@main def duplicate(x: Int, x: Int): Unit = ()\n@main def val(): Unit = ()", []Entry{}},
		{"extension (x: Int)\n  @main def nested(): Unit = ()\n@main def actual(): Unit = ()", []Entry{{3, "actual"}}},
		{"package p\nobject Outer:\n  object Inner extends App\n  @main def nested(): Unit = ()\n  def wrapper =\n    def main(args: Array[String]): Unit = ()\nobject Correct:\n  def main(args: Array[String]): Unit = ()\n  def other =\n    object Hidden extends App\n@main def outside(): Unit = ()\n", []Entry{{7, "p.Correct"}, {11, "p.outside"}}},
		{"package p\nclass Hidden:\n  object Other extends App\n  @main def nested(): Unit = ()\ndef wrapper =\n  object Local extends App\n  @main def nested2(): Unit = ()\nprivate object No extends App\n@main private def hidden(): Unit = ()\n@main def invalid[T](): Unit = ()\n@main def unknown(x: Other): Unit = ()\n@main def wrong(x: Int* , y: Int): Unit = ()\n@main def implicitArgs(using x: Int): Unit = ()\n@main def noBody(): Unit\nobject NoMain:\n  def main(args: Array[String]): Int = 1\nobject Incomplete extends App:\n", []Entry{}},
		{"object Brace {\n  def nested =\n    def main(args: Array[String]): Unit = ()\n}\nobject Valid {\n  def main(args: Array[String]):\n    Int = 1\n}\n@main def good(): Unit = ()\n", []Entry{{9, "good"}}},
		{"val x = s\"nested ${ \"object Fake extends App\" } @main def Fake2(): Unit = ()\"\n/* @main def Comment(): Unit = () */\nval s = \"\"\"\n@main def Fake3(): Unit = ()\nobject Fake4 extends App\n\"\"\"\n@main def real(): Unit = ()", []Entry{{7, "real"}}},
		{"@main def clash(): Unit = ()\nobject clash extends App\n@main def only(): Unit = ()", []Entry{{3, "only"}}},
		{"\ufeffpackage p\r\n@main\r\ndef actual(args: String*): Unit = ()\r\n", []Entry{{3, "p.actual"}}},
	}
	for _, c := range cases {
		got := discover(c.s)
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("source %s\ngot %#v want %#v", c.s, got, c.want)
		}
	}
}
