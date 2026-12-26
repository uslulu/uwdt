#include <jni.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

static jbyteArray result(JNIEnv *env, char *s) {
    if (!s) return NULL;
    jsize n = strlen(s);
    jbyteArray a = (*env)->NewByteArray(env, n);
    if (a) (*env)->SetByteArrayRegion(env, a, 0, n, (jbyte*)s);
    free(s);
    return a;
}

JNIEXPORT jbyteArray JNICALL Java_ru_uslulu_uwdt_MainActivity_runCore(JNIEnv *env, jclass cls, jbyteArray profile, jstring id) {
    jsize n = (*env)->GetArrayLength(env, profile);
    char *raw = calloc(n + 1, 1);
    if (!raw) return NULL;
    (*env)->GetByteArrayRegion(env, profile, 0, n, (jbyte*)raw);
    const char *device = (*env)->GetStringUTFChars(env, id, NULL);
    char *out = uwStart(raw, (char*) device);
    (*env)->ReleaseStringUTFChars(env, id, device);
    free(raw);
    return result(env, out);
}
JNIEXPORT jbyteArray JNICALL Java_ru_uslulu_uwdt_MainActivity_pollConfig(JNIEnv *env, jclass cls) {
    return result(env, uwPoll());
}
JNIEXPORT void JNICALL Java_ru_uslulu_uwdt_MainActivity_stopCore(JNIEnv *env, jclass cls) {
    uwStop();
}
