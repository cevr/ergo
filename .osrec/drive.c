// drive ROOT OSREC: runs OSREC once per authored input, with exactly that
// environment and working directory, and prints the corpus lines.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

static char root[512], exe[512];

static void run(const char *path, const char *arg0, const char *cwd, const char *gone, const char *kind, char **env) {
	fflush(stdout);
	pid_t p = fork();
	if (p == 0) {
		char *argv[64];
		int n = 0;
		argv[n++] = (char *)arg0;
		argv[n++] = root;
		argv[n++] = (char *)kind;
		if (chdir(cwd)) { perror(cwd); _exit(90); }
		if (gone && rmdir(gone)) { perror(gone); _exit(91); }
		char here[1024];
		if (strcmp(kind, "getwd")) {
			for (char **e = env; *e; e++) argv[n++] = *e;
		} else {
			argv[n++] = getcwd(here, sizeof here) ? here : "";
		}
		argv[n] = 0;
		execve(path, argv, env);
		perror(path);
		_exit(92);
	}
	int st;
	waitpid(p, &st, 0);
	if (st) { fprintf(stderr, "%s failed: %d\n", kind, st); exit(1); }
}

static char *at(const char *fmt) {
	char *s = malloc(1024);
	snprintf(s, 1024, fmt, root, root);
	return s;
}

#define ENV(...) (char *[]){__VA_ARGS__ __VA_OPT__(,) 0}

int main(int argc, char **argv) {
	(void)argc;
	strcpy(root, argv[1]);
	strcpy(exe, argv[2]);
	run(exe, exe, "/", 0, "errno", ENV());

	char **envs[] = {
		ENV(), ENV("A=1"), ENV("A="), ENV("A=b=c"), ENV("A=="), ENV("A=1", "A=2"), ENV("A=1", "B=2", "A=3", "B="),
		ENV("A=", "A=2"), ENV("NOEQUALS"), ENV("NOEQUALS", "A=1"), ENV("A", "A=1"), ENV("=x"), ENV("="), ENV("=C:=x", "A=1"),
		ENV("", "A=1"), ENV("a=1", "A=2"), ENV("A B=c d"), ENV(" A= 1"), ENV("UNICODE=h\xc3\xa9llo", "\xc3\x89=1"),
		ENV("BASH_FUNC_f%%=() { :; }", "_=/bin/env"), ENV("Z=26", "M=13", "A=1", "Z=0", "M"),
	};
	for (size_t i = 0; i < sizeof envs / sizeof *envs; i++) run(exe, exe, "/", 0, "environ", envs[i]);

	char **dirs[] = {
		ENV(), ENV("HOME="), ENV("HOME=/home/ada"), ENV("HOME=/"), ENV("HOME=/home/ada/"), ENV("HOME=ada"), ENV("HOME=./ada"),
		ENV("USER=ada"), ENV("USER=/home/bob", "HOME=/home/ada"), ENV("HOME=/home/a b"), ENV("HOME=/home/ada", "HOME=/home/bob"),
		ENV("XDG_CACHE_HOME=/c", "XDG_CONFIG_HOME=/g"), ENV("HOME=/home/ada", "XDG_CACHE_HOME=/c", "XDG_CONFIG_HOME=/g"),
		ENV("HOME=/home/ada", "XDG_CACHE_HOME=/c"), ENV("HOME=/home/ada", "XDG_CONFIG_HOME=/g"),
		ENV("HOME=/home/ada", "XDG_CACHE_HOME=", "XDG_CONFIG_HOME="), ENV("HOME=/home/ada", "XDG_CACHE_HOME=c", "XDG_CONFIG_HOME=g"),
		ENV("HOME=ada", "XDG_CACHE_HOME=/c/", "XDG_CONFIG_HOME=/g/../h"), ENV("XDG_CACHE_HOME=./c", "XDG_CONFIG_HOME=../g"),
	};
	for (size_t i = 0; i < sizeof dirs / sizeof *dirs; i++) run(exe, exe, "/", 0, "dirs", dirs[i]);

	mkdir(at("%s/wd"), 0755);
	mkdir(at("%s/other"), 0755);
	mkdir(at("%s/a b"), 0755);
	fclose(fopen(at("%s/file"), "w"));
	if (symlink(at("%s/wd"), at("%s/link")) || symlink(at("%s/loop"), at("%s/loop"))) return 1;
	char *wd = at("%s/wd");
	char **wds[] = {
		ENV(at("PWD=%s/wd")), ENV(), ENV("PWD="), ENV("PWD=."), ENV("PWD=wd"), ENV(at("PWD=%s/other")), ENV(at("PWD=%s/missing")),
		ENV(at("PWD=%s/link")), ENV(at("PWD=%s/loop")), ENV(at("PWD=%s/file")), ENV(at("PWD=%s/file/x")), ENV(at("PWD=%s/wd/")),
		ENV(at("PWD=%s/wd/.")), ENV(at("PWD=%s/other/../wd")), ENV("PWD=/"),
	};
	for (size_t i = 0; i < sizeof wds / sizeof *wds; i++) run(exe, exe, wd, 0, "getwd", wds[i]);
	run(exe, exe, at("%s/a b"), 0, "getwd", ENV());
	run(exe, exe, "/", 0, "getwd", ENV());
	char **gones[] = {ENV(at("PWD=%s/gone")), ENV(), ENV(at("PWD=%s/wd"))};
	for (size_t i = 0; i < sizeof gones / sizeof *gones; i++) {
		mkdir(at("%s/gone"), 0755);
		run(exe, exe, at("%s/gone"), at("%s/gone"), "getwd", gones[i]);
	}

	if (link(exe, at("%s/wd/prog"))) { perror("link"); return 1; }
	if (symlink(at("%s/wd/prog"), at("%s/other/prog"))) return 1;
	run(at("%s/wd/prog"), "prog", "/", 0, "exe", ENV());
	run("./prog", "./prog", wd, 0, "exe", ENV());
	run("../wd/prog", "elsewhere", at("%s/other"), 0, "exe", ENV("PWD=/"));
	run(at("%s/other/prog"), "prog", "/", 0, "exe", ENV());
	return 0;
}
