package ru.uslulu.uwdt;

interface ICore {
    byte[] run(in byte[] profile, String device);
    byte[] poll();
    void stop();
}
