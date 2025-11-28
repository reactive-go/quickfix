// Copyright (c) quickfixengine.org  All rights reserved.
//
// This file may be distributed under the terms of the quickfixengine.org
// license as defined by quickfixengine.org and appearing in the file
// LICENSE included in the packaging of this file.
//
// This file is provided AS IS with NO WARRANTY OF ANY KIND, INCLUDING
// THE WARRANTY OF DESIGN, MERCHANTABILITY AND FITNESS FOR A
// PARTICULAR PURPOSE.
//
// See http://www.quickfixengine.org/LICENSE for licensing information.
//
// Contact ask@quickfixengine.org if any conditions of this licensing
// are not clear to you.

package quickfix

import (
	"github.com/quickfixgo/quickfix/datadictionary"
)

const (
	UserDefinedTagMin int = 5000
)

// Validator validates a FIX message.
type Validator interface {
	Validate(*Message) MessageRejectError
}

// Validator2 is an interface that allows for validating a message and collecting all errors.
type Validator2 interface {
	ValidateAll(*Message, []MessageRejectError) ([]MessageRejectError, bool)
}

// ValidatorSet is an interface that combines Validator and Validator2.
type ValidatorSet interface {
	Validator
	Validator2
}

// ValidatorSettings describe validation behavior.
type ValidatorSettings struct {
	CheckFieldsOutOfOrder     bool
	RejectInvalidMessage      bool
	AllowUnknownMessageFields bool
	CheckUserDefinedFields    bool
}

// Default configuration for message validation.
// See http://www.quickfixengine.org/quickfix/doc/html/configuration.html.
var defaultValidatorSettings = ValidatorSettings{
	CheckFieldsOutOfOrder:     true,
	RejectInvalidMessage:      true,
	AllowUnknownMessageFields: false,
	CheckUserDefinedFields:    true,
}

type fixValidator struct {
	dataDictionary *datadictionary.DataDictionary
	settings       ValidatorSettings
}

type fixtValidator struct {
	transportDataDictionary *datadictionary.DataDictionary
	appDataDictionary       *datadictionary.DataDictionary
	settings                ValidatorSettings
}

// NewValidator creates a FIX message validator from the given data dictionaries.
func NewValidator(settings ValidatorSettings, appDataDictionary,
	transportDataDictionary *datadictionary.DataDictionary) ValidatorSet {
	if transportDataDictionary != nil {
		return &fixtValidator{
			transportDataDictionary: transportDataDictionary,
			appDataDictionary:       appDataDictionary,
			settings:                settings,
		}
	}
	return &fixValidator{
		dataDictionary: appDataDictionary,
		settings:       settings,
	}
}

// Validate tests the message against the provided data dictionary.
func (v *fixValidator) Validate(msg *Message) MessageRejectError {
	rejects, _ := v.ValidateAll(msg, nil)
	if len(rejects) == 0 {
		return nil
	}
	return rejects[0]
}

// ValidateAll validates the message and returns all rejection errors found.
func (v *fixValidator) ValidateAll(msg *Message, rejects []MessageRejectError) (
	[]MessageRejectError, bool) {
	if !msg.Header.Has(tagMsgType) {
		return append(rejects, RequiredTagMissing(tagMsgType)), true
	}
	msgType, err := msg.Header.GetString(tagMsgType)
	if err != nil {
		return append(rejects, err), true
	}

	result := validatorResult{
		rejects: rejects,
		done:    false,
	}
	validateFIX(v.dataDictionary, v.settings, msgType, msg, &result)
	return result.rejects, result.done
}

// Validate tests the message against the provided transport and app data dictionaries.
// If the message is an admin message, it will be validated against the transport data dictionary.
func (v *fixtValidator) Validate(msg *Message) MessageRejectError {
	rejects, _ := v.ValidateAll(msg, nil)
	if len(rejects) == 0 {
		return nil
	}
	return rejects[0]
}

// ValidateAll validates the message against the transport and app data dictionaries and returns all rejection errors found.
// If the message is an admin message, it will be validated against the transport data dictionary.
func (v *fixtValidator) ValidateAll(msg *Message, rejects []MessageRejectError) (
	[]MessageRejectError, bool) {
	if !msg.Header.Has(tagMsgType) {
		return append(rejects, RequiredTagMissing(tagMsgType)), true
	}
	msgType, err := msg.Header.GetString(tagMsgType)
	if err != nil {
		return append(rejects, err), true
	}

	result := validatorResult{
		rejects: rejects,
		done:    false,
	}
	if isAdminMessageType([]byte(msgType)) {
		validateFIX(v.transportDataDictionary, v.settings, msgType, msg, &result)
	} else {
		validateFIXT(v.transportDataDictionary, v.appDataDictionary, v.settings, msgType, msg,
			&result)
	}
	return result.rejects, result.done
}

func validateFIX(d *datadictionary.DataDictionary, settings ValidatorSettings, msgType string,
	msg *Message, result *validatorResult) {
	if err := validateMsgType(d, msgType, msg); err != nil {
		result.appendReject(err)
		result.done = true
		return
	}

	validateRequired(d, d, msgType, msg, result)
	if result.done {
		return
	}

	if settings.CheckFieldsOutOfOrder {
		validateOrder(msg, result)
		if result.done {
			return
		}
	}

	if settings.RejectInvalidMessage {
		validateFields(d, d, settings, msgType, msg, result)
		if result.done {
			return
		}

		validateWalk(d, d, settings, msgType, msg, result)
		if result.done {
			return
		}
	}
}

func validateFIXT(transportDD, appDD *datadictionary.DataDictionary, settings ValidatorSettings,
	msgType string, msg *Message, result *validatorResult) {
	if err := validateMsgType(appDD, msgType, msg); err != nil {
		result.appendReject(err)
		result.done = true
		return
	}

	validateRequired(transportDD, appDD, msgType, msg, result)
	if result.done {
		return
	}

	if settings.CheckFieldsOutOfOrder {
		validateOrder(msg, result)
		if result.done {
			return
		}
	}

	if settings.RejectInvalidMessage {
		validateFields(transportDD, appDD, settings, msgType, msg, result)
		if result.done {
			return
		}

		validateWalk(transportDD, appDD, settings, msgType, msg, result)
		if result.done {
			return
		}
	}
}

func validateMsgType(d *datadictionary.DataDictionary, msgType string, _ *Message) MessageRejectError {
	if _, validMsgType := d.Messages[msgType]; !validMsgType {
		return InvalidMessageType()
	}
	return nil
}

// validatorResult is a structure used to accumulate validation errors during the validation process.
type validatorResult struct {
	rejects []MessageRejectError
	done    bool
}

// appendReject adds a new rejection error to the result list.
func (rcv *validatorResult) appendReject(err MessageRejectError) {
	rcv.rejects = append(rcv.rejects, err)
}

func validateWalk(transportDD *datadictionary.DataDictionary,
	appDD *datadictionary.DataDictionary, settings ValidatorSettings, msgType string, msg *Message, result *validatorResult) {
	remainingFields := msg.fields
	iteratedTags := make(datadictionary.TagSet)

	var messageDef *datadictionary.MessageDef
	var fieldDef *datadictionary.FieldDef
	var ok bool

	for len(remainingFields) > 0 {
		field := remainingFields[0]
		tag := field.tag

		switch {
		case tag.IsHeader():
			messageDef = transportDD.Header
		case tag.IsTrailer():
			messageDef = transportDD.Trailer
		default: // is body
			messageDef = appDD.Messages[msgType]
		}

		if _, duplicate := iteratedTags[int(tag)]; duplicate {
			result.appendReject(tagAppearsMoreThanOnce(tag))
		}
		iteratedTags.Add(int(tag))

		if fieldDef, ok = messageDef.Fields[int(tag)]; !ok {
			if !checkFieldNotDefined(settings, tag) {
				result.appendReject(TagNotDefinedForThisMessageType(tag))
			}
			remainingFields = remainingFields[1:]
			continue
		}

		remainingFields = validateVisitField(fieldDef, remainingFields, result)
		if result.done {
			return
		}
	}

	// FIXME: when would this condition ever be true?
	if len(remainingFields) != 0 {
		result.appendReject(TagNotDefinedForThisMessageType(remainingFields[0].tag))
	}
}

func validateVisitField(fieldDef *datadictionary.FieldDef, fields []TagValue,
	result *validatorResult) []TagValue {
	if fieldDef.IsGroup() {
		return validateVisitGroupField(fieldDef, fields, result)
	}

	return fields[1:]
}

func validateVisitGroupField(fieldDef *datadictionary.FieldDef, fieldStack []TagValue,
	result *validatorResult) []TagValue {
	numInGroupTag := fieldStack[0].tag
	var numInGroup FIXInt

	if err := numInGroup.Read(fieldStack[0].value); err != nil {
		result.appendReject(IncorrectDataFormatForValue(numInGroupTag))
		result.done = true
		return nil
	}

	fieldStack = fieldStack[1:]

	var childDefs []*datadictionary.FieldDef
	groupCount := 0

	for len(fieldStack) > 0 {

		// Start of repeating group.
		if int(fieldStack[0].tag) == fieldDef.Fields[0].Tag() {
			childDefs = fieldDef.Fields
			groupCount++
		}

		// Group complete.
		if len(childDefs) == 0 {
			break
		}

		if int(fieldStack[0].tag) == childDefs[0].Tag() {
			fieldStack = validateVisitField(childDefs[0], fieldStack, result)
			if result.done {
				return fieldStack
			}
		} else {
			if childDefs[0].Required() {
				result.appendReject(RequiredTagMissing(Tag(childDefs[0].Tag())))
				result.done = true
				return fieldStack
			}
		}

		childDefs = childDefs[1:]
	}

	if groupCount != int(numInGroup) {
		result.appendReject(incorrectNumInGroupCountForRepeatingGroup(numInGroupTag))
		result.done = true
		return fieldStack
	}

	return fieldStack
}

func validateOrder(msg *Message, result *validatorResult) {
	inHeader := true
	inTrailer := false
	for _, field := range msg.fields {
		t := field.tag
		switch {
		case inHeader && t.IsHeader():
		case inHeader && !t.IsHeader():
			inHeader = false
		case !inHeader && t.IsHeader():
			result.appendReject(tagSpecifiedOutOfRequiredOrder(t))
		case t.IsTrailer():
			inTrailer = true
		case inTrailer && !t.IsTrailer():
			result.appendReject(tagSpecifiedOutOfRequiredOrder(t))
		}
	}
}

func validateRequired(transportDD *datadictionary.DataDictionary,
	appDD *datadictionary.DataDictionary, msgType string, message *Message, result *validatorResult) {
	validateRequiredFieldMap(message, transportDD.Header.RequiredTags, message.Header.FieldMap,
		result)
	validateRequiredFieldMap(message, appDD.Messages[msgType].RequiredTags,
		message.Body.FieldMap, result)
	validateRequiredFieldMap(message, transportDD.Trailer.RequiredTags, message.Trailer.FieldMap,
		result)
}

func validateRequiredFieldMap(_ *Message, requiredTags map[int]struct{}, fieldMap FieldMap,
	result *validatorResult) {
	for required := range requiredTags {
		requiredTag := Tag(required)
		if !fieldMap.Has(requiredTag) {
			result.appendReject(RequiredTagMissing(requiredTag))
		}
	}
}

func validateFields(transportDD *datadictionary.DataDictionary,
	appDD *datadictionary.DataDictionary,
	settings ValidatorSettings,
	msgType string,
	message *Message,
	result *validatorResult,
) {
	for _, field := range message.fields {
		switch {
		case field.tag.IsHeader():
			if err := validateField(transportDD, settings, transportDD.Header.Tags, field); err != nil {
				result.appendReject(err)
			}
		case field.tag.IsTrailer():
			if err := validateField(transportDD, settings, transportDD.Trailer.Tags, field); err != nil {
				result.appendReject(err)
			}
		default:
			if err := validateField(appDD, settings, appDD.Messages[msgType].Tags, field); err != nil {
				result.appendReject(err)
			}
		}
	}
}

func getFieldType(d *datadictionary.DataDictionary, field int) (*datadictionary.FieldType, bool) {
	fieldType, isMessageField := d.FieldTypeByTag[field]
	return fieldType, isMessageField
}

func checkFieldNotDefined(settings ValidatorSettings, field Tag) bool {
	fail := false
	if int(field) < UserDefinedTagMin {
		fail = !settings.AllowUnknownMessageFields
	} else {
		fail = settings.CheckUserDefinedFields
	}
	return !fail
}

func validateField(d *datadictionary.DataDictionary,
	settings ValidatorSettings,
	_ datadictionary.TagSet,
	field TagValue,
) MessageRejectError {
	if len(field.value) == 0 {
		return TagSpecifiedWithoutAValue(field.tag)
	}

	fieldType, isMessageField := getFieldType(d, int(field.tag))
	if !isMessageField && !checkFieldNotDefined(settings, field.tag) {
		return InvalidTagNumber(field.tag)
	}

	if !isMessageField {
		return nil
	}

	allowedValues := d.FieldTypeByTag[int(field.tag)].Enums
	if len(allowedValues) != 0 {
		if _, validValue := allowedValues[string(field.value)]; !validValue {
			return ValueIsIncorrect(field.tag)
		}
	}

	var prototype FieldValue
	switch fieldType.Type {
	case "MULTIPLESTRINGVALUE", "MULTIPLEVALUESTRING":
		fallthrough
	case "MULTIPLECHARVALUE":
		fallthrough
	case "CHAR":
		fallthrough
	case "CURRENCY":
		fallthrough
	case "DATA":
		fallthrough
	case "MONTHYEAR":
		fallthrough
	case "LOCALMKTDATE", "DATE":
		fallthrough
	case "EXCHANGE":
		fallthrough
	case "LANGUAGE":
		fallthrough
	case "XMLDATA":
		fallthrough
	case "COUNTRY":
		fallthrough
	case "UTCTIMEONLY":
		fallthrough
	case "UTCDATEONLY", "UTCDATE":
		fallthrough
	case "TZTIMEONLY":
		fallthrough
	case "TZTIMESTAMP":
		fallthrough
	case "STRING":
		prototype = new(FIXString)

	case "BOOLEAN":
		prototype = new(FIXBoolean)

	case "LENGTH":
		fallthrough
	case "DAYOFMONTH":
		fallthrough
	case "NUMINGROUP":
		fallthrough
	case "SEQNUM":
		fallthrough
	case "INT":
		prototype = new(FIXInt)

	case "UTCTIMESTAMP", "TIME":
		prototype = new(FIXUTCTimestamp)

	case "QTY", "QUANTITY":
		fallthrough
	case "AMT":
		fallthrough
	case "PRICE":
		fallthrough
	case "PRICEOFFSET":
		fallthrough
	case "PERCENTAGE":
		fallthrough
	case "FLOAT":
		prototype = new(FIXFloat)

	}

	if err := prototype.Read(field.value); err != nil {
		return IncorrectDataFormatForValue(field.tag)
	}

	return nil
}
