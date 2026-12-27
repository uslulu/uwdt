// macOS-only experiment. Inspect only sockets created here, never the system table.
#include <arpa/inet.h>
#include <err.h>
#include <libproc.h>
#include <stdbool.h>
#include <stdio.h>
#include <string.h>
#include <sys/proc_info.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

#define CHECK(expr) do { if (!(expr)) errx(1, "line %d: %s", __LINE__, #expr); } while (0)

struct flow {
    int protocol;
    struct sockaddr_storage local, remote;
};

static struct sockaddr_storage endpoint(int fd) {
    struct sockaddr_storage addr = {0};
    socklen_t len = sizeof(addr);
    CHECK(getsockname(fd, (struct sockaddr *)&addr, &len) == 0);
    return addr;
}

static int bound_socket(int family, int protocol) {
    int fd = socket(family, protocol == IPPROTO_TCP ? SOCK_STREAM : SOCK_DGRAM, protocol);
    CHECK(fd >= 0);
    struct sockaddr_in v4 = {.sin_family = AF_INET, .sin_addr.s_addr = htonl(INADDR_LOOPBACK)};
    struct sockaddr_in6 v6 = {.sin6_family = AF_INET6, .sin6_addr = IN6ADDR_LOOPBACK_INIT};
    if (family == AF_INET) {
        CHECK(bind(fd, (struct sockaddr *)&v4, sizeof(v4)) == 0);
    } else {
        CHECK(bind(fd, (struct sockaddr *)&v6, sizeof(v6)) == 0);
    }
    return fd;
}

static bool same_endpoint(const struct sockaddr_storage *addr, int port,
                          const struct in_addr *v4, const struct in6_addr *v6) {
    if (addr->ss_family == AF_INET) {
        const struct sockaddr_in *a = (const struct sockaddr_in *)addr;
        return a->sin_port == port && a->sin_addr.s_addr == v4->s_addr;
    }
    const struct sockaddr_in6 *a = (const struct sockaddr_in6 *)addr;
    return a->sin6_port == port && IN6_ARE_ADDR_EQUAL(&a->sin6_addr, v6);
}

// Only the unscoped loopback addresses used by the experiment are supported.
static bool matches(pid_t pid, int fd, const struct flow *flow) {
    struct socket_fdinfo info;
    CHECK(proc_pidfdinfo(pid, fd, PROC_PIDFDSOCKETINFO, &info, sizeof(info)) == sizeof(info));
    const struct socket_info *s = &info.psi;
    if (s->soi_family != flow->local.ss_family || s->soi_protocol != flow->protocol)
        return false;
    const struct in_sockinfo *ip = flow->protocol == IPPROTO_TCP
        ? &s->soi_proto.pri_tcp.tcpsi_ini : &s->soi_proto.pri_in;
    return same_endpoint(&flow->local, ip->insi_lport, &ip->insi_laddr.ina_46.i46a_addr4, &ip->insi_laddr.ina_6)
        && same_endpoint(&flow->remote, ip->insi_fport, &ip->insi_faddr.ina_46.i46a_addr4, &ip->insi_faddr.ina_6);
}

enum decision { block, tunnel, direct };

// Simulate a verified app rule. Unknown or shared ownership never permits direct.
static enum decision decide(unsigned owners, bool selected, bool inclusion, bool vpn_up) {
    if (owners == 1 && selected != inclusion)
        return direct;
    return vpn_up ? tunnel : block;
}

static void trial(int family, int protocol) {
    int server = bound_socket(family, protocol);
    int client = bound_socket(family, protocol);
    struct flow flow = {protocol, endpoint(client), endpoint(server)};
    struct sockaddr *peer = (struct sockaddr *)&flow.remote;
    if (protocol == IPPROTO_TCP) {
        CHECK(listen(server, 1) == 0);
    } else {
        char c;
        CHECK(sendto(client, "x", 1, 0, peer, peer->sa_len) == 1);
        CHECK(recv(server, &c, 1, 0) == 1 && c == 'x');
        CHECK(!matches(getpid(), client, &flow)); // sendto did not persist the peer
    }
    CHECK(connect(client, peer, peer->sa_len) == 0);
    int accepted = -1;
    if (protocol == IPPROTO_TCP) {
        accepted = accept(server, NULL, NULL);
        CHECK(accepted >= 0);
        CHECK(!matches(getpid(), accepted, &flow));
    }
    CHECK(!matches(getpid(), server, &flow));
    pid_t self = getpid();
    const int iterations = 10000;
    uint64_t start = clock_gettime_nsec_np(CLOCK_MONOTONIC_RAW);
    for (int i = 0; i < iterations; ++i)
        CHECK(matches(self, client, &flow));
    uint64_t elapsed = clock_gettime_nsec_np(CLOCK_MONOTONIC_RAW) - start;

    int gate[2];
    CHECK(pipe(gate) == 0);
    pid_t child = fork();
    CHECK(child >= 0);
    if (!child) {
        close(gate[1]);
        char c;
        _exit(read(gate[0], &c, 1) == 0 ? 0 : 1);
    }
    close(gate[0]);
    unsigned owners = matches(self, client, &flow) + matches(child, client, &flow);
    close(gate[1]);
    int status;
    CHECK(waitpid(child, &status, 0) == child && WIFEXITED(status) && WEXITSTATUS(status) == 0);
    CHECK(owners == 2);
    CHECK(decide(owners, true, false, true) == tunnel);
    CHECK(decide(owners, false, true, false) == block);
    printf("%s IPv%d %.0f ns/query, inherited owners %u\n", protocol == IPPROTO_TCP ? "TCP" : "UDP",
           family == AF_INET ? 4 : 6, (double)elapsed / iterations, owners);
    close(client);
    close(server);
    if (accepted >= 0) close(accepted);
}

// Compare scanning a fixed, known owner set against filtering by a stable
// local port first. A real implementation must invalidate the candidate set
// on fork, exec, FD transfer, close and network changes before allowing direct.
static void benchmark_candidates(void) {
    enum { count = 32, requests = 3200 };
    int server = bound_socket(AF_INET, IPPROTO_UDP);
    struct sockaddr_storage remote = endpoint(server);
    int fds[count];
    struct flow flows[count];
    for (int i = 0; i < count; ++i) {
        fds[i] = bound_socket(AF_INET, IPPROTO_UDP);
        CHECK(connect(fds[i], (struct sockaddr *)&remote, remote.ss_len) == 0);
        flows[i] = (struct flow){IPPROTO_UDP, endpoint(fds[i]), remote};
    }
    pid_t self = getpid();
    for (int filter = 0; filter <= 1; ++filter) {
        uint64_t start = clock_gettime_nsec_np(CLOCK_MONOTONIC_RAW);
        for (int i = 0; i < requests; ++i) {
            const struct flow *query = &flows[i % count];
            unsigned hits = 0;
            for (int j = 0; j < count; ++j) {
                if (filter && ((const struct sockaddr_in *)&flows[j].local)->sin_port !=
                              ((const struct sockaddr_in *)&query->local)->sin_port)
                    continue;
                hits += matches(self, fds[j], query);
            }
            CHECK(hits == 1);
        }
        uint64_t elapsed = clock_gettime_nsec_np(CLOCK_MONOTONIC_RAW) - start;
        printf("UDP IPv4 %s %.0f ns/query\n", filter ? "prefilter" : "scan", (double)elapsed / requests);
    }
    // A cached descriptor can be reused by an unrelated socket.
    CHECK(dup2(fds[1], fds[0]) == fds[0]);
    CHECK(!matches(self, fds[0], &flows[0]));
    for (int i = 0; i < count; ++i) close(fds[i]);
    close(server);
}

int main(void) {
    alarm(20);
    CHECK(decide(0, true, false, true) == tunnel);
    CHECK(decide(1, true, false, true) == direct);
    CHECK(decide(1, false, false, true) == tunnel);
    CHECK(decide(1, true, true, true) == tunnel);
    CHECK(decide(1, false, true, true) == direct);
    CHECK(decide(1, true, true, false) == block);
    trial(AF_INET, IPPROTO_TCP);
    trial(AF_INET6, IPPROTO_TCP);
    trial(AF_INET, IPPROTO_UDP);
    trial(AF_INET6, IPPROTO_UDP);
    benchmark_candidates();
    return 0;
}
