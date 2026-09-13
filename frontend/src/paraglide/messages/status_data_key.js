/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_Data_KeyInputs */

const en_status_data_key = /** @type {(inputs: Status_Data_KeyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Data key`)
};

const en_xa2_status_data_key = /** @type {(inputs: Status_Data_KeyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ðàťà ķèý ъеz]`)
};

/**
* | output |
* | --- |
* | "Data key" |
*
* @param {Status_Data_KeyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_data_key = /** @type {((inputs?: Status_Data_KeyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_Data_KeyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_data_key(inputs)
	return en_status_data_key(inputs)
});