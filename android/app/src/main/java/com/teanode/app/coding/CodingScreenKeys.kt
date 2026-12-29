package com.teanode.app.coding

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.teanode.app.R

/** Keys for a pane that cannot be reached through its question or composer. */
@Composable
internal fun CodingScreenKeys(sessionId: String, isIdle: Boolean, onKey: (String) -> Unit) {
    var isPickerOpen by remember { mutableStateOf(false) }
    var idleInterruptCount by remember(sessionId) { mutableIntStateOf(0) }
    LaunchedEffect(isIdle) { if (!isIdle) idleInterruptCount = 0 }
    fun press(keyName: String) {
        idleInterruptCount = if (isIdle && keyName == "ctrl+c") idleInterruptCount + 1 else 0
        onKey(keyName)
    }
    val keys = listOf(
        "esc" to R.string.coding_key_esc, "tab" to R.string.coding_key_tab,
        "shift+tab" to R.string.coding_key_shift_tab, "up" to R.string.coding_key_up,
        "down" to R.string.coding_key_down, "left" to R.string.coding_key_left,
        "right" to R.string.coding_key_right, "enter" to R.string.coding_key_enter,
        "backspace" to R.string.coding_key_backspace, "ctrl+c" to R.string.coding_key_ctrl_c,
    )
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            keys.forEach { (keyName, label) ->
                OutlinedButton(onClick = { press(keyName) }) { Text(stringResource(label)) }
            }
            OutlinedButton(onClick = { isPickerOpen = true }) { Text(stringResource(R.string.coding_key_more)) }
        }
        if (isIdle && idleInterruptCount == 1) Text(stringResource(R.string.coding_key_idle_warning))
    }
    if (isPickerOpen) CodingKeyPicker(onDismiss = { isPickerOpen = false }, onPress = { keyName ->
        isPickerOpen = false
        press(keyName)
    })
}

@Composable
private fun CodingKeyPicker(onDismiss: () -> Unit, onPress: (String) -> Unit) {
    var character by remember { mutableStateOf("") }
    var selectedKey by remember { mutableStateOf("") }
    var isCtrl by remember { mutableStateOf(false) }
    var isAlt by remember { mutableStateOf(false) }
    var isShift by remember { mutableStateOf(false) }
    var isChoicesOpen by remember { mutableStateOf(false) }
    val keyName = selectedKey.ifEmpty { character.takeIf { it.length == 1 }.orEmpty() }
    val combined = (if (isCtrl) "ctrl+" else "") + (if (isAlt) "alt+" else "") + (if (isShift) "shift+" else "") + keyName
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.coding_key_more)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf(
                    Triple(R.string.coding_key_ctrl, isCtrl, { checked: Boolean -> isCtrl = checked }),
                    Triple(R.string.coding_key_alt, isAlt, { checked: Boolean -> isAlt = checked }),
                    Triple(R.string.coding_key_shift, isShift, { checked: Boolean -> isShift = checked }),
                ).forEach { (label, checked, setChecked) ->
                    Row { Checkbox(checked, onCheckedChange = setChecked); Text(stringResource(label), Modifier.padding(top = 12.dp)) }
                }
                OutlinedTextField(
                    character, onValueChange = { text -> character = text.take(1); selectedKey = "" },
                    label = { Text(stringResource(R.string.coding_key_character)) }, singleLine = true,
                )
                OutlinedButton(onClick = { isChoicesOpen = true }) {
                    Text(selectedKey.ifEmpty { stringResource(R.string.coding_key_special) })
                }
                DropdownMenu(isChoicesOpen, onDismissRequest = { isChoicesOpen = false }) {
                    (listOf("space") + (1..12).map { number -> "f$number" }).forEach { option ->
                        DropdownMenuItem(text = { Text(option) }, onClick = { selectedKey = option; character = ""; isChoicesOpen = false })
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = { onPress(combined) }, enabled = keyName.isNotEmpty()) { Text(stringResource(R.string.coding_key_press)) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.coding_key_cancel)) } },
    )
}
