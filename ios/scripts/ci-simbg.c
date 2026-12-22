// Throwaway: how late a background-QoS thread inside the simulator runs.
#include <pthread.h>
#include <stdio.h>
#include <sys/time.h>
#include <unistd.h>
static double now(void) { struct timeval t; gettimeofday(&t, 0); return t.tv_sec + t.tv_usec / 1e6; }
int main(int c, char **v) {
  FILE *f = fopen(v[1], "a");
  pthread_set_qos_class_self_np(QOS_CLASS_BACKGROUND, 0);
  for (;;) {
    double t = now();
    usleep(100000);
    double late = now() - t - 0.1;
    if (late > 0.2) { fprintf(f, "%.2f %.2f 0\n", t, late); fflush(f); }
  }
}
