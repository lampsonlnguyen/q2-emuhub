#ifndef _DLFCN_H
#define _DLFCN_H
/* libdl.so.2, glibc 2.28: opened at run time for libcurl and libssl */
#define RTLD_LAZY 1
#define RTLD_NOW 2
void *dlopen(const char *, int);
void *dlsym(void *, const char *);
char *dlerror(void);
int dlclose(void *);
#endif
