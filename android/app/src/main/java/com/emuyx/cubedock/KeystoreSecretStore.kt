package com.emuyx.cubedock

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import mobile.SecretStore
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Encrypts CubeDock credential files with an AES-256-GCM key held by the
 * Android Keystore. The key never leaves the Keystore; files written by older
 * builds are migrated from plaintext on first read.
 */
class KeystoreSecretStore : SecretStore {
    private val keyAlias = "cubedock-secrets-v1"
    private val magic = byteArrayOf(0x43, 0x44, 0x4B, 0x01) // CDK1
    private val lock = Any()

    override fun save(path: String, value: String) {
        synchronized(lock) {
            val file = File(path)
            file.parentFile?.mkdirs()
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.ENCRYPT_MODE, key())
            val iv = cipher.iv
            val encrypted = cipher.doFinal(value.toByteArray(Charsets.UTF_8))

            val payload = ByteArrayOutputStream()
            payload.write(magic)
            payload.write(iv.size)
            payload.write(iv)
            payload.write(encrypted)

            val temp = File.createTempFile(".cubedock-", ".tmp", file.parentFile)
            FileOutputStream(temp).use { it.write(payload.toByteArray()) }
            if (!temp.renameTo(file)) {
                file.delete()
                if (!temp.renameTo(file)) {
                    temp.copyTo(file, overwrite = true)
                    temp.delete()
                }
            }
        }
    }

    override fun load(path: String): String {
        synchronized(lock) {
            val file = File(path)
            if (!file.exists()) return ""
            val raw = file.readBytes()
            if (raw.size < magic.size || !raw.copyOfRange(0, magic.size).contentEquals(magic)) {
                // Earlier Android builds stored these files as plaintext 0600.
                val legacy = raw.toString(Charsets.UTF_8)
                runCatching { save(path, legacy) }
                return legacy
            }
            var offset = magic.size
            if (raw.size <= offset) throw IOException("invalid secret file")
            val ivLength = raw[offset].toInt() and 0xFF
            offset += 1
            if (ivLength <= 0 || ivLength > 32 || raw.size < offset + ivLength) {
                throw IOException("invalid secret file")
            }
            val iv = raw.copyOfRange(offset, offset + ivLength)
            offset += ivLength
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, iv))
            val plain = cipher.doFinal(raw, offset, raw.size - offset)
            return String(plain, Charsets.UTF_8)
        }
    }

    override fun description(): String = "Android Keystore (AES-GCM)"

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(keyAlias, null) as? SecretKey)?.let { return it }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(
            KeyGenParameterSpec.Builder(
                keyAlias,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return generator.generateKey()
    }

    private companion object {
        const val TRANSFORMATION = "AES/GCM/NoPadding"
    }
}
