/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ version: NonNullable<unknown> }} Status_Data_Key_ValueInputs */

const en_status_data_key_value = /** @type {(inputs: Status_Data_Key_ValueInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`v${i?.version}`)
};

const en_xa2_status_data_key_value = /** @type {(inputs: Status_Data_Key_ValueInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[ѵ${i?.version}]`)
};

/**
* | output |
* | --- |
* | "v{version}" |
*
* @param {Status_Data_Key_ValueInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_data_key_value = /** @type {((inputs: Status_Data_Key_ValueInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_Data_Key_ValueInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_data_key_value(inputs)
	return en_status_data_key_value(inputs)
});