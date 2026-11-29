package com.parewes.uniconnect

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.LuminanceSource
import com.google.zxing.MultiFormatReader
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import kotlin.math.max

/** QR-код из картинки (скриншот, фото) — для подписок и ключей серверов. */
object Qr {
    fun decode(ctx: Context, uri: Uri): String? {
        val original = try {
            ctx.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it) }
        } catch (_: Exception) { null } ?: return null
        var bmp: Bitmap = original
        val side = max(bmp.width, bmp.height)
        if (side > 1600) {
            val k = 1600f / side
            bmp = Bitmap.createScaledBitmap(original, (original.width * k).toInt(), (original.height * k).toInt(), true)
        }
        val px = IntArray(bmp.width * bmp.height)
        bmp.getPixels(px, 0, bmp.width, 0, 0, bmp.width, bmp.height)
        val source: LuminanceSource = RGBLuminanceSource(bmp.width, bmp.height, px)
        val hints = mapOf(
            DecodeHintType.TRY_HARDER to true,
            DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
        )
        for (src in listOf(source, source.invert())) {
            try {
                return MultiFormatReader().decode(BinaryBitmap(HybridBinarizer(src)), hints).text
            } catch (_: Exception) {
            }
        }
        return null
    }
}
